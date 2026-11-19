package usecases

import (
	"bytes"
	"context"
	"sort"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	apperrors "maderera/backend/platform/errors"
)

type GetConsolidatedStockInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
}

type GetConsolidatedStockUseCase struct {
	repo InventoryRepository
}

func NewGetConsolidatedStockUseCase(repo InventoryRepository) *GetConsolidatedStockUseCase {
	return &GetConsolidatedStockUseCase{repo: repo}
}

func (uc *GetConsolidatedStockUseCase) Execute(ctx context.Context, input GetConsolidatedStockInput) ([]ConsolidatedVariantStockDTO, error) {
	// 1. Verificación de permiso ver_stock desde la matriz autoritativa de Fase 2
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionViewStock) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Determinación de alcance por rol
	var targetWarehouses []uuid.UUID
	if !identitydomain.IsGlobalRole(input.ActorRole) {
		if len(input.ActorWarehouseIDs) == 0 {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
		targetWarehouses = input.ActorWarehouseIDs
	}

	// 3. Consulta de saldos por sedes autorizadas (nil para global = todas las sedes activas)
	balances, err := uc.repo.GetStockForWarehouses(ctx, targetWarehouses)
	if err != nil {
		return nil, err
	}

	// 4. Consolidación agregada por variante con orden determinista por UUID
	variantOrder := make([]uuid.UUID, 0)
	groups := make(map[uuid.UUID]*ConsolidatedVariantStockDTO)

	for _, b := range balances {
		dto := StockBalanceDTO{
			VariantID:    b.VariantID,
			WarehouseID:  b.WarehouseID,
			CurrentStock: b.CurrentStock,
			UpdatedAt:    b.UpdatedAt,
		}

		group, exists := groups[b.VariantID]
		if !exists {
			group = &ConsolidatedVariantStockDTO{
				VariantID:         b.VariantID,
				TotalStock:        0,
				WarehouseBalances: make([]StockBalanceDTO, 0),
			}
			groups[b.VariantID] = group
			variantOrder = append(variantOrder, b.VariantID)
		}
		group.TotalStock += b.CurrentStock
		group.WarehouseBalances = append(group.WarehouseBalances, dto)
	}

	// Orden canónico por bytes de UUID para coincidir con ORDER BY de PostgreSQL
	sort.Slice(variantOrder, func(i, j int) bool {
		return bytes.Compare(variantOrder[i][:], variantOrder[j][:]) < 0
	})

	result := make([]ConsolidatedVariantStockDTO, len(variantOrder))
	for i, vID := range variantOrder {
		result[i] = *groups[vID]
	}

	return result, nil
}
