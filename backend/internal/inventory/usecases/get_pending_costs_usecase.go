package usecases

import (
	"context"
	"time"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	apperrors "maderera/backend/platform/errors"
)

type GetPendingCostsInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       *uuid.UUID
	CursorSeq         int64
	Limit             int
}

type PendingCostDTO struct {
	Seq             int64     `json:"seq"`
	LineID          uuid.UUID `json:"line_id"`
	DocumentID      uuid.UUID `json:"document_id"`
	WarehouseID     uuid.UUID `json:"warehouse_id"`
	VariantID       uuid.UUID `json:"variant_id"`
	ProductName     string    `json:"product_name"`
	CanonicalKey    string    `json:"canonical_key"`
	Quantity        int       `json:"quantity"`
	ReferenceText   string    `json:"reference_text,omitempty"`
	Supplier        string    `json:"supplier,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	CreatedByUserID uuid.UUID `json:"created_by_user_id"`
}

type GetPendingCostsResult struct {
	Items      []PendingCostDTO `json:"items"`
	NextCursor *int64           `json:"next_cursor,omitempty"`
}

type GetPendingCostsUseCase struct {
	repo InventoryRepository
}

func NewGetPendingCostsUseCase(repo InventoryRepository) *GetPendingCostsUseCase {
	return &GetPendingCostsUseCase{repo: repo}
}

func (uc *GetPendingCostsUseCase) Execute(ctx context.Context, input GetPendingCostsInput) (*GetPendingCostsResult, error) {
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

	items, nextCursor, err := uc.repo.GetPendingCosts(ctx, targetWarehouseID, allowedIDs, input.CursorSeq, limit)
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
