package usecases

import (
	"context"
	"time"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	apperrors "maderera/backend/platform/errors"
)

type GetUnregularizedStockInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       *uuid.UUID
}

type UnregularizedStockDTO struct {
	WarehouseID      uuid.UUID  `json:"warehouse_id"`
	WarehouseName    string     `json:"warehouse_name"`
	VariantID        uuid.UUID  `json:"variant_id"`
	ProductName      string     `json:"product_name"`
	CanonicalKey     string     `json:"canonical_key"`
	CurrentStock     int        `json:"current_stock"`
	LastExitDate     *time.Time `json:"last_exit_date,omitempty"`
	LastObservations *string    `json:"last_observations,omitempty"`
}

type GetUnregularizedStockResult struct {
	Items []UnregularizedStockDTO `json:"items"`
}

type GetUnregularizedStockUseCase struct {
	repo InventoryRepository
}

func NewGetUnregularizedStockUseCase(repo InventoryRepository) *GetUnregularizedStockUseCase {
	return &GetUnregularizedStockUseCase{repo: repo}
}

func (uc *GetUnregularizedStockUseCase) Execute(ctx context.Context, input GetUnregularizedStockInput) (*GetUnregularizedStockResult, error) {
	// 1. RBAC: Estrictamente Dueño y Administrativo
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
				return &GetUnregularizedStockResult{Items: []UnregularizedStockDTO{}}, nil
			}
			allowedIDs = input.ActorWarehouseIDs
		}
	}

	items, err := uc.repo.GetUnregularizedStock(ctx, targetWarehouseID, allowedIDs)
	if err != nil {
		return nil, err
	}

	dtos := make([]UnregularizedStockDTO, len(items))
	for i, item := range items {
		dtos[i] = UnregularizedStockDTO{
			WarehouseID:      item.WarehouseID,
			WarehouseName:    item.WarehouseName,
			VariantID:        item.VariantID,
			ProductName:      item.ProductName,
			CanonicalKey:     item.CanonicalKey,
			CurrentStock:     item.CurrentStock,
			LastExitDate:     item.LastExitDate,
			LastObservations: item.LastObservations,
		}
	}

	return &GetUnregularizedStockResult{
		Items: dtos,
	}, nil
}
