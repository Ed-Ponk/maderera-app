package usecases

import (
	"context"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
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

func (uc *GetWarehouseStockUseCase) Execute(ctx context.Context, input GetWarehouseStockInput) ([]StockBalanceDTO, error) {
	// 1. Verificación de permiso ver_stock desde la matriz autoritativa de Fase 2
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionViewStock) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Verificación de alcance por sede ANTES de consultar base de datos
	if !identitydomain.IsGlobalRole(input.ActorRole) {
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

	// 3. Verificación de sede activa
	active, err := uc.repo.IsWarehouseActive(ctx, input.WarehouseID)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "la sede no existe o se encuentra inactiva")
	}

	balances, err := uc.repo.GetStockByWarehouse(ctx, input.WarehouseID)
	if err != nil {
		return nil, err
	}

	dtos := make([]StockBalanceDTO, len(balances))
	for i, b := range balances {
		dtos[i] = StockBalanceDTO{
			VariantID:    b.VariantID,
			WarehouseID:  b.WarehouseID,
			CurrentStock: b.CurrentStock,
			UpdatedAt:    b.UpdatedAt,
		}
	}
	return dtos, nil
}
