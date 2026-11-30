package usecases

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
	"maderera/backend/platform/db"
	apperrors "maderera/backend/platform/errors"
)

type ChangePasswordInput struct {
	UserID          uuid.UUID
	CurrentPassword string
	NewPassword     string
	ClientIP        string
	UserAgent       string
}

type ChangePasswordUseCase struct {
	uow       db.UnitOfWork
	userRepo  repositories.UserRepository
	tokenRepo repositories.RefreshTokenRepository
	auditRepo auditRepos.AuditRepository
	jwtSecret string
}

func NewChangePasswordUseCase(
	uow db.UnitOfWork,
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo auditRepos.AuditRepository,
	jwtSecret string,
) *ChangePasswordUseCase {
	return &ChangePasswordUseCase{
		uow:       uow,
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		auditRepo: auditRepo,
		jwtSecret: jwtSecret,
	}
}

// Execute actualiza la contraseña, invalida todas las sesiones previas y emite
// una sesión nueva (access token con token_version incrementado + nueva familia de refresh token)
// dentro de una única transacción atómica.
func (uc *ChangePasswordUseCase) Execute(ctx context.Context, input ChangePasswordInput) (*LoginOutput, error) {
	if err := auth.ValidatePasswordPolicy(input.NewPassword); err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	if input.CurrentPassword == input.NewPassword {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la nueva contraseña no puede ser idéntica a la actual")
	}

	newHash, err := auth.HashPassword(input.NewPassword)
	if err != nil {
		return nil, fmt.Errorf("error hasheando nueva contrasena: %w", err)
	}

	rawRefreshToken, tokenHash, err := GenerateSecureToken(32)
	if err != nil {
		return nil, fmt.Errorf("error generando nuevo refresh token: %w", err)
	}

	var result *LoginOutput
	err = uc.uow.WithinTx(ctx, func(ctx context.Context, tx db.Tx) error {
		lockedUser, txErr := uc.userRepo.GetByIDForUpdateWithTx(ctx, tx, input.UserID)
		if txErr != nil {
			return fmt.Errorf("error bloqueando usuario para cambio de clave: %w", txErr)
		}
		if lockedUser == nil {
			return apperrors.New(apperrors.CodeNotFound)
		}
		if !lockedUser.IsActive {
			return apperrors.New(apperrors.CodeUserInactive)
		}

		match, txErr := auth.VerifyPassword(lockedUser.PasswordHash, input.CurrentPassword)
		if txErr != nil || !match {
			return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la contraseña actual es incorrecta")
		}

		// 1. Actualiza hash y limpia must_change_password
		if txErr := uc.userRepo.UpdatePasswordWithTx(ctx, tx, lockedUser.ID, newHash, false); txErr != nil {
			return fmt.Errorf("error actualizando contrasena en base de datos: %w", txErr)
		}

		// 2. Incrementa token_version para rechazar de inmediato cualquier access token previo
		newVersion, txErr := uc.userRepo.IncrementTokenVersionWithTx(ctx, tx, lockedUser.ID)
		if txErr != nil {
			return fmt.Errorf("error incrementando token_version: %w", txErr)
		}

		// 3. Revoca TODAS las sesiones previas del usuario antes de crear la familia nueva
		if txErr := uc.tokenRepo.RevokeAllForUserWithTx(ctx, tx, lockedUser.ID); txErr != nil {
			return fmt.Errorf("error revocando sesiones previas: %w", txErr)
		}

		// 4. Crea una familia nueva de refresh token
		familyID := uuid.New()
		newRefresh := &domain.RefreshToken{
			FamilyID:  familyID,
			UserID:    lockedUser.ID,
			TokenHash: tokenHash,
			IsUsed:    false,
			IsRevoked: false,
			ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
		}
		if txErr := uc.tokenRepo.CreateWithTx(ctx, tx, newRefresh); txErr != nil {
			return fmt.Errorf("error persistiendo nuevo refresh token: %w", txErr)
		}

		// 5. Carga sedes y genera el access token con el token_version nuevo
		warehouses, txErr := uc.userRepo.GetUserWarehousesWithTx(ctx, tx, lockedUser.ID)
		if txErr != nil {
			return fmt.Errorf("error obteniendo sedes del usuario: %w", txErr)
		}

		accessToken, txErr := auth.GenerateAccessToken(
			lockedUser.ID,
			lockedUser.Email,
			lockedUser.RoleID,
			newVersion,
			uc.jwtSecret,
			15*time.Minute,
		)
		if txErr != nil {
			return fmt.Errorf("error generando nuevo access token: %w", txErr)
		}

		// 6. Registra la auditoria dentro de la misma transaccion
		if txErr := uc.auditRepo.InsertTx(ctx, tx, &auditDomain.AuditEntry{
			Action:     "auth.password_changed",
			ActorID:    &lockedUser.ID,
			ActorRole:  lockedUser.RoleID,
			IPAddress:  input.ClientIP,
			UserAgent:  input.UserAgent,
			EntityType: "user",
			EntityID:   lockedUser.ID.String(),
			NewData: map[string]interface{}{
				"must_change_password": false,
				"new_token_version":    newVersion,
				"new_family_id":        familyID.String(),
			},
		}); txErr != nil {
			return fmt.Errorf("error registrando auditoria de cambio de clave: %w", txErr)
		}

		lockedUser.PasswordHash = newHash
		lockedUser.MustChangePassword = false
		lockedUser.TokenVersion = newVersion

		result = &LoginOutput{
			AccessToken:        accessToken,
			RawRefreshToken:    rawRefreshToken,
			User:               lockedUser,
			Warehouses:         warehouses,
			MustChangePassword: false,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}
