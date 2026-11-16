package usecases

import (
	"context"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
	apperrors "maderera/backend/platform/errors"
)

type GetWarehouseStockInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
}

type GetWarehouseStockUseCase struct {
	repo InventoryRepository
}

func NewGetWarehouseStockUseCase(repo InventoryRepository) *GetWarehouseStockUseCase {
	return &GetWarehouseStockUseCase{repo: repo}
}

func (uc *GetWarehouseStockUseCase) Execute(ctx context.Context, input GetWarehouseStockInput) ([]domain.StockBalance, error) {
	// 1. Verificación de alcance por sede ANTES de consultar
	if input.ActorRole != "dueño" {
		inScope := false
		for _, wID := range input.ActorWarehouseIDs {
			if wID == input.WarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	// 2. Verificación de sede activa
	active, err := uc.repo.IsWarehouseActive(ctx, input.WarehouseID)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "la sede no existe o se encuentra inactiva")
	}

	return uc.repo.GetStockByWarehouse(ctx, input.WarehouseID)
}
