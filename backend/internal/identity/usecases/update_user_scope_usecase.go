package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
	apperrors "maderera/backend/platform/errors"
)

type UpdateUserScopeInput struct {
	TargetUserID uuid.UUID
	NewRole      string
	WarehouseIDs []uuid.UUID
	ActorID      uuid.UUID
	ActorRole    string
	ClientIP     string
	UserAgent    string
}

type UpdateUserScopeUseCase struct {
	userRepo  repositories.UserRepository
	auditRepo auditRepos.AuditRepository
}

func NewUpdateUserScopeUseCase(
	userRepo repositories.UserRepository,
	auditRepo auditRepos.AuditRepository,
) *UpdateUserScopeUseCase {
	return &UpdateUserScopeUseCase{
		userRepo:  userRepo,
		auditRepo: auditRepo,
	}
}

func (uc *UpdateUserScopeUseCase) Execute(ctx context.Context, input UpdateUserScopeInput) error {
	user, err := uc.userRepo.GetByID(ctx, input.TargetUserID)
	if err != nil || user == nil {
		return apperrors.New(apperrors.CodeNotFound)
	}

	currWarehouses, err := uc.userRepo.GetUserWarehouses(ctx, input.TargetUserID)
	if err != nil {
		return fmt.Errorf("error obteniendo sedes actuales: %w", err)
	}

	var currWStrings, newWStrings []string
	for _, w := range currWarehouses {
		currWStrings = append(currWStrings, w.String())
	}
	for _, w := range input.WarehouseIDs {
		newWStrings = append(newWStrings, w.String())
	}

	before := map[string]interface{}{
		"role_id":    user.RoleID,
		"warehouses": currWStrings,
	}
	after := map[string]interface{}{
		"role_id":    input.NewRole,
		"warehouses": newWStrings,
	}

	if input.NewRole != "" && input.NewRole != user.RoleID {
		if err := uc.userRepo.UpdateRole(ctx, user.ID, input.NewRole); err != nil {
			return err
		}
	}

	if err := uc.userRepo.ReplaceUserWarehouses(ctx, user.ID, input.WarehouseIDs); err != nil {
		return err
	}

	// Al cambiar roles o sedes, se incrementa token_version para invalidar sesiones vigentes
	_, _ = uc.userRepo.IncrementTokenVersion(ctx, user.ID)

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"user.scope_updated",
		actorInfo,
		"user",
		user.ID.String(),
		nil,
		before,
		after,
	)

	return uc.auditRepo.Insert(ctx, entry)
}
