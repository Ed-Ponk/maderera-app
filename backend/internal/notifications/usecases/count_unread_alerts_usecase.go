package usecases

import (
	"context"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/notifications/repositories"
	apperrors "maderera/backend/platform/errors"
)

type CountUnreadAlertsInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       *uuid.UUID
}

type CountUnreadAlertsUseCase struct {
	repo repositories.AlertRepository
}

func NewCountUnreadAlertsUseCase(repo repositories.AlertRepository) *CountUnreadAlertsUseCase {
	return &CountUnreadAlertsUseCase{repo: repo}
}

func (uc *CountUnreadAlertsUseCase) Execute(ctx context.Context, input CountUnreadAlertsInput) (int, error) {
	normRole := identitydomain.NormalizeRole(input.ActorRole)
	if normRole != identitydomain.RoleDueno && normRole != identitydomain.RoleAdministrativo {
		return 0, apperrors.New(apperrors.CodePermissionDenied)
	}

	var allowedIDs []uuid.UUID
	targetWarehouseID := input.WarehouseID

	if !identitydomain.IsGlobalRole(input.ActorRole) {
		if targetWarehouseID != nil {
			inScope := false
			for _, wID := range input.ActorWarehouseIDs {
				if wID == *targetWarehouseID {
					inScope = true
					break
				}
			}
			if !inScope {
				return 0, apperrors.New(apperrors.CodeWarehouseOutOfScope)
			}
		} else {
			if len(input.ActorWarehouseIDs) == 0 {
				return 0, nil
			}
			allowedIDs = input.ActorWarehouseIDs
		}
	}

	return uc.repo.CountUnreadAlerts(ctx, targetWarehouseID, allowedIDs)
}
