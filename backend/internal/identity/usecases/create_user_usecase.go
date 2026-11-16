package usecases

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
	apperrors "maderera/backend/platform/errors"
)

type CreateUserInput struct {
	Email        string
	FullName     string
	RoleID       string
	WarehouseIDs []uuid.UUID
	ActorID      uuid.UUID
	ActorRole    string
	ClientIP     string
	UserAgent    string
}

type CreateUserOutput struct {
	User              *domain.User
	TemporaryPassword string
}

type CreateUserUseCase struct {
	userRepo  repositories.UserRepository
	auditRepo auditRepos.AuditRepository
}

func NewCreateUserUseCase(
	userRepo repositories.UserRepository,
	auditRepo auditRepos.AuditRepository,
) *CreateUserUseCase {
	return &CreateUserUseCase{
		userRepo:  userRepo,
		auditRepo: auditRepo,
	}
}

func (uc *CreateUserUseCase) Execute(ctx context.Context, input CreateUserInput) (*CreateUserOutput, error) {
	email := strings.TrimSpace(strings.ToLower(input.Email))
	if email == "" {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "El correo electrónico es obligatorio.")
	}

	roleID := strings.TrimSpace(input.RoleID)
	validRoles := map[string]bool{
		"dueño":             true,
		"administrativo":    true,
		"ventas":            true,
		"encargado_almacen": true,
	}
	if !validRoles[roleID] {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "El rol especificado no es válido.")
	}

	// Verificar si el correo ya existe
	existing, err := uc.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("error verificando correo existente: %w", err)
	}
	if existing != nil {
		return nil, apperrors.New(apperrors.CodeEmailAlreadyExists)
	}

	// Generar contraseña temporal segura con crypto/rand
	tempPassword, err := auth.GenerateSecureTemporaryPassword()
	if err != nil {
		return nil, fmt.Errorf("error generando contraseña temporal: %w", err)
	}

	hash, err := auth.HashPassword(tempPassword)
	if err != nil {
		return nil, fmt.Errorf("error hasheando contraseña temporal: %w", err)
	}

	newUser := &domain.User{
		ID:                 uuid.New(),
		Email:              email,
		FullName:           strings.TrimSpace(input.FullName),
		PasswordHash:       hash,
		RoleID:             roleID,
		IsActive:           true,
		MustChangePassword: true,
		TokenVersion:       1,
	}

	if err := uc.userRepo.Create(ctx, newUser); err != nil {
		return nil, fmt.Errorf("error guardando nuevo usuario: %w", err)
	}

	if len(input.WarehouseIDs) > 0 {
		if err := uc.userRepo.AssignUserWarehouses(ctx, newUser.ID, input.WarehouseIDs); err != nil {
			return nil, fmt.Errorf("error asignando sedes: %w", err)
		}
	}

	// Registrar en auditoría sin incluir secretos (BuildEntryFromDiff filtra hashes y contraseñas)
	var wStrings []string
	for _, wid := range input.WarehouseIDs {
		wStrings = append(wStrings, wid.String())
	}

	afterDiff := map[string]interface{}{
		"id":                   newUser.ID.String(),
		"email":                newUser.Email,
		"full_name":            newUser.FullName,
		"role_id":              newUser.RoleID,
		"is_active":            newUser.IsActive,
		"must_change_password": newUser.MustChangePassword,
		"warehouses":           wStrings,
		// Se pasan explícitamente campos sensibles para certificar que BuildEntryFromDiff los omite
		"password_hash":      newUser.PasswordHash,
		"temporary_password": tempPassword,
	}

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"user.created",
		actorInfo,
		"user",
		newUser.ID.String(),
		nil,
		nil,
		afterDiff,
	)

	_ = uc.auditRepo.Insert(ctx, entry)

	return &CreateUserOutput{
		User:              newUser,
		TemporaryPassword: tempPassword,
	}, nil
}
