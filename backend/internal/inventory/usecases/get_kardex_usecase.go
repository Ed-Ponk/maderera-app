package usecases

import (
	"context"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
	apperrors "maderera/backend/platform/errors"
)

type GetKardexInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
	VariantID         uuid.UUID
	StartDate         *time.Time
	EndDate           *time.Time
	Limit             int
	Offset            int
	AfterSeq          *int64
}

type GetKardexUseCase struct {
	repo InventoryRepository
}

func NewGetKardexUseCase(repo InventoryRepository) *GetKardexUseCase {
	return &GetKardexUseCase{repo: repo}
}

func (uc *GetKardexUseCase) Execute(ctx context.Context, input GetKardexInput) ([]domain.KardexEntry, error) {
	// 1. Validar parámetros requeridos
	if input.WarehouseID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id es requerido")
	}
	if input.VariantID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "variant_id es requerido")
	}

	// 2. Validar alcance de sede (Dueño tiene alcance global, los demás deben tener la sede asignada)
	if input.ActorRole != "dueño" {
		hasScope := false
		for _, wid := range input.ActorWarehouseIDs {
			if wid == input.WarehouseID {
				hasScope = true
				break
			}
		}
		if !hasScope {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	// 3. Validar existencia y estado activo de la sede
	active, err := uc.repo.IsWarehouseActive(ctx, input.WarehouseID)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
	}

	// 4. Límite acotado (default 50, max 100)
	limit := input.Limit
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}

	// 5. Consultar entradas de kardex ordenadas por seq ASC
	return uc.repo.GetKardex(ctx, domain.KardexFilter{
		WarehouseID: input.WarehouseID,
		VariantID:   input.VariantID,
		StartDate:   input.StartDate,
		EndDate:     input.EndDate,
		Limit:       limit,
		Offset:      input.Offset,
		AfterSeq:    input.AfterSeq,
	})
}
