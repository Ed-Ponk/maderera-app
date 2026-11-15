package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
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
	userRepo  repositories.UserRepository
	tokenRepo repositories.RefreshTokenRepository
	auditRepo auditRepos.AuditRepository
}

func NewChangePasswordUseCase(
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo auditRepos.AuditRepository,
) *ChangePasswordUseCase {
	return &ChangePasswordUseCase{
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		auditRepo: auditRepo,
	}
}

func (uc *ChangePasswordUseCase) Execute(ctx context.Context, input ChangePasswordInput) error {
	if err := auth.ValidatePasswordPolicy(input.NewPassword); err != nil {
		return apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	if input.CurrentPassword == input.NewPassword {
		return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la nueva contraseña no puede ser idéntica a la actual")
	}

	user, err := uc.userRepo.GetByID(ctx, input.UserID)
	if err != nil || user == nil {
		return apperrors.New(apperrors.CodeNotFound)
	}

	if !user.IsActive {
		return apperrors.New(apperrors.CodeUserInactive)
	}

	match, err := auth.VerifyPassword(user.PasswordHash, input.CurrentPassword)
	if err != nil || !match {
		return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la contraseña actual es incorrecta")
	}

	newHash, err := auth.HashPassword(input.NewPassword)
	if err != nil {
		return fmt.Errorf("error hasheando nueva contrasena: %w", err)
	}

	// Actualiza contraseña e invalida must_change_password
	if err := uc.userRepo.UpdatePassword(ctx, user.ID, newHash, false); err != nil {
		return fmt.Errorf("error actualizando contrasena en base de datos: %w", err)
	}

	// Incrementa token_version para forzar reautenticacion y revoca refresh tokens previos
	if _, err := uc.userRepo.IncrementTokenVersion(ctx, user.ID); err != nil {
		return fmt.Errorf("error incrementando token_version: %w", err)
	}
	_ = uc.tokenRepo.RevokeAllForUser(ctx, user.ID)

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "auth.password_changed",
		ActorID:    &user.ID,
		ActorRole:  user.RoleID,
		IPAddress:  input.ClientIP,
		UserAgent:  input.UserAgent,
		EntityType: "user",
		EntityID:   user.ID.String(),
		NewData: map[string]interface{}{
			"must_change_password": false,
		},
	})

	return nil
}
