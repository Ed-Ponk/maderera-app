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
	apperrors "maderera/backend/platform/errors"
)

type UpdateUserInput struct {
	TargetUserID uuid.UUID
	FullName     *string
	RoleID       *string
	IsActive     *bool
	WarehouseIDs []uuid.UUID
	ActorID      uuid.UUID
	ActorRole    string
	ClientIP     string
	UserAgent    string
}

type UpdateUserUseCase struct {
	userRepo  repositories.UserRepository
	auditRepo auditRepos.AuditRepository
}

func NewUpdateUserUseCase(
	userRepo repositories.UserRepository,
	auditRepo auditRepos.AuditRepository,
) *UpdateUserUseCase {
	return &UpdateUserUseCase{
		userRepo:  userRepo,
		auditRepo: auditRepo,
	}
}

func (uc *UpdateUserUseCase) Execute(ctx context.Context, input UpdateUserInput) (*domain.User, error) {
	user, err := uc.userRepo.GetByID(ctx, input.TargetUserID)
	if err != nil || user == nil {
		return nil, apperrors.New(apperrors.CodeNotFound)
	}

	currWarehouses, err := uc.userRepo.GetUserWarehouses(ctx, input.TargetUserID)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo sedes asignadas: %w", err)
	}

	var currWStrings []string
	for _, wid := range currWarehouses {
		currWStrings = append(currWStrings, wid.String())
	}

	beforeDiff := map[string]interface{}{
		"full_name":  user.FullName,
		"role_id":    user.RoleID,
		"is_active":  user.IsActive,
		"warehouses": currWStrings,
	}

	// 1. Manejo de cambio de rol
	if input.RoleID != nil && *input.RoleID != "" && *input.RoleID != user.RoleID {
		newRole := strings.TrimSpace(*input.RoleID)
		validRoles := map[string]bool{
			"dueño":             true,
			"administrativo":    true,
			"ventas":            true,
			"encargado_almacen": true,
		}
		if !validRoles[newRole] {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "El rol especificado no es válido.")
		}

		if err := uc.userRepo.UpdateRoleWithLastOwnerCheck(ctx, user.ID, newRole); err != nil {
			return nil, err
		}
		user.RoleID = newRole
	}

	// 2. Manejo de cambio de estado activo/inactivo
	if input.IsActive != nil && *input.IsActive != user.IsActive {
		if !*input.IsActive {
			// Desactivación exige regla del último dueño
			if err := uc.userRepo.DeactivateWithLastOwnerCheck(ctx, user.ID); err != nil {
				return nil, err
			}
		} else {
			if err := uc.userRepo.ActivateUser(ctx, user.ID); err != nil {
				return nil, err
			}
		}
		user.IsActive = *input.IsActive
	}

	// 3. Manejo de nombre completo
	if input.FullName != nil {
		fullName := strings.TrimSpace(*input.FullName)
		if fullName != "" && fullName != user.FullName {
			if err := uc.userRepo.UpdateUser(ctx, user.ID, fullName, user.RoleID, user.IsActive); err != nil {
				return nil, err
			}
			user.FullName = fullName
		}
	}

	// 4. Manejo de sedes asignadas
	if input.WarehouseIDs != nil {
		if err := uc.userRepo.ReplaceUserWarehouses(ctx, user.ID, input.WarehouseIDs); err != nil {
			return nil, fmt.Errorf("error reemplazando sedes: %w", err)
		}
		_, _ = uc.userRepo.IncrementTokenVersion(ctx, user.ID)
		currWarehouses = input.WarehouseIDs
	}

	var newWStrings []string
	for _, wid := range currWarehouses {
		newWStrings = append(newWStrings, wid.String())
	}

	afterDiff := map[string]interface{}{
		"full_name":  user.FullName,
		"role_id":    user.RoleID,
		"is_active":  user.IsActive,
		"warehouses": newWStrings,
	}

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"user.updated",
		actorInfo,
		"user",
		user.ID.String(),
		nil,
		beforeDiff,
		afterDiff,
	)

	_ = uc.auditRepo.Insert(ctx, entry)

	return user, nil
}
