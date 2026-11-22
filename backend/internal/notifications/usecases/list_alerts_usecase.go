package usecases

import (
	"context"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/notifications/domain"
	"maderera/backend/internal/notifications/repositories"
	apperrors "maderera/backend/platform/errors"
)

type ListAlertsInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       *uuid.UUID
	Severity          string
	AlertType         string
	UnresolvedOnly    bool
	Limit             int
	Offset            int
}

type ListAlertsResult struct {
	Alerts []domain.Alert `json:"alerts"`
	Total  int            `json:"total"`
}

type ListAlertsUseCase struct {
	repo repositories.AlertRepository
}

func NewListAlertsUseCase(repo repositories.AlertRepository) *ListAlertsUseCase {
	return &ListAlertsUseCase{repo: repo}
}

func (uc *ListAlertsUseCase) Execute(ctx context.Context, input ListAlertsInput) (*ListAlertsResult, error) {
	// 1. RBAC: Solo Dueño y Administrativo tienen acceso a la bandeja de alertas
	normRole := identitydomain.NormalizeRole(input.ActorRole)
	if normRole != identitydomain.RoleDueno && normRole != identitydomain.RoleAdministrativo {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Control de alcance por sede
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
				return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
			}
		} else {
			if len(input.ActorWarehouseIDs) == 0 {
				return &ListAlertsResult{Alerts: []domain.Alert{}, Total: 0}, nil
			}
			allowedIDs = input.ActorWarehouseIDs
		}
	}

	alerts, total, err := uc.repo.ListAlerts(
		ctx,
		targetWarehouseID,
		allowedIDs,
		input.Severity,
		input.AlertType,
		input.UnresolvedOnly,
		input.Limit,
		input.Offset,
	)
	if err != nil {
		return nil, err
	}

	return &ListAlertsResult{
		Alerts: alerts,
		Total:  total,
	}, nil
}
