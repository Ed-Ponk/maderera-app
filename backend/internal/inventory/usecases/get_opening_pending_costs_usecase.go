package usecases

import (
	"context"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	apperrors "maderera/backend/platform/errors"
)

type GetOpeningPendingCostsUseCase struct {
	repo InventoryRepository
}

func NewGetOpeningPendingCostsUseCase(repo InventoryRepository) *GetOpeningPendingCostsUseCase {
	return &GetOpeningPendingCostsUseCase{repo: repo}
}

func (uc *GetOpeningPendingCostsUseCase) Execute(ctx context.Context, input GetPendingCostsInput) (*GetPendingCostsResult, error) {
	// 1. RBAC: Solo Dueño y Administrativo (permiso ver_costos_compra)
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionViewCosts) {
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
				return &GetPendingCostsResult{Items: []PendingCostDTO{}}, nil
			}
			allowedIDs = input.ActorWarehouseIDs
		}
	}

	limit := input.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	items, nextCursor, err := uc.repo.GetOpeningPendingCosts(ctx, targetWarehouseID, allowedIDs, input.CursorSeq, limit)
	if err != nil {
		return nil, err
	}

	dtos := make([]PendingCostDTO, len(items))
	for i, item := range items {
		dtos[i] = PendingCostDTO{
			Seq:             item.Seq,
			LineID:          item.LineID,
			DocumentID:      item.DocumentID,
			WarehouseID:     item.WarehouseID,
			VariantID:       item.VariantID,
			ProductName:     item.ProductName,
			CanonicalKey:    item.CanonicalKey,
			Quantity:        item.QuantityDelta,
			ReferenceText:   item.ReferenceText,
			Supplier:        item.Supplier,
			CreatedAt:       item.CreatedAt,
			CreatedByUserID: item.CreatedByUserID,
		}
	}

	return &GetPendingCostsResult{
		Items:      dtos,
		NextCursor: nextCursor,
	}, nil
}
