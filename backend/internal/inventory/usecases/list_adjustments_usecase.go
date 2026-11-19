package usecases

import (
	"context"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
	apperrors "maderera/backend/platform/errors"
)

type ListAdjustmentsInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       *uuid.UUID
	Limit             int
	Offset            int
}

type ListAdjustmentsUseCase struct {
	repo InventoryRepository
}

func NewListAdjustmentsUseCase(repo InventoryRepository) *ListAdjustmentsUseCase {
	return &ListAdjustmentsUseCase{
		repo: repo,
	}
}

func (uc *ListAdjustmentsUseCase) Execute(ctx context.Context, input ListAdjustmentsInput) ([]domain.AdjustmentSummary, error) {
	// 1. RBAC: Solo dueño y administrativo tienen acceso al historial de ajustes
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return nil, apperrors.NewWithMessage(apperrors.CodePermissionDenied, "no tienes permiso para listar ajustes de inventario")
	}

	var targetWarehouses []uuid.UUID

	// 2. Determinación y validación de alcance por rol
	if input.ActorRole == "dueño" {
		if input.WarehouseID != nil && *input.WarehouseID != uuid.Nil {
			targetWarehouses = []uuid.UUID{*input.WarehouseID}
		}
	} else {
		// Administrativo
		if input.WarehouseID != nil && *input.WarehouseID != uuid.Nil {
			allowed := false
			for _, wID := range input.ActorWarehouseIDs {
				if wID == *input.WarehouseID {
					allowed = true
					break
				}
			}
			if !allowed {
				return nil, apperrors.NewWithMessage(apperrors.CodeWarehouseOutOfScope, "la sede solicitada no pertenece a tu alcance operativo")
			}
			targetWarehouses = []uuid.UUID{*input.WarehouseID}
		} else {
			if len(input.ActorWarehouseIDs) == 0 {
				return nil, apperrors.NewWithMessage(apperrors.CodeWarehouseOutOfScope, "el usuario no tiene sedes operativas asignadas")
			}
			targetWarehouses = input.ActorWarehouseIDs
		}
	}

	limit := input.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := input.Offset
	if offset < 0 {
		offset = 0
	}

	return uc.repo.ListAdjustments(ctx, targetWarehouses, limit, offset)
}
