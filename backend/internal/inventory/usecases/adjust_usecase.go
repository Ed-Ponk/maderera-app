package usecases

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
)

type AdjustmentLineInput struct {
	VariantID     uuid.UUID
	QuantityDelta int
}

type RegisterAdjustmentInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
	ReasonCode        string
	ReferenceText     string
	Observations      string
	Lines             []AdjustmentLineInput
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type RegisterAdjustmentResult struct {
	DocumentID     uuid.UUID
	Replayed       bool
	ResponseStatus int
	TotalLines     int
	CreatedAt      time.Time
}

type RegisterAdjustmentUseCase struct {
	executor *MovementExecutor
}

func NewRegisterAdjustmentUseCase(repo InventoryRepository, clk clock.Clock) *RegisterAdjustmentUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &RegisterAdjustmentUseCase{
		executor: NewMovementExecutor(repo, clk),
	}
}

func (uc *RegisterAdjustmentUseCase) Execute(ctx context.Context, input RegisterAdjustmentInput) (*RegisterAdjustmentResult, error) {
	// 1. Observación obligatoria en ajustes según el documento de diseño
	if strings.TrimSpace(input.Observations) == "" {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la observacion es obligatoria para registrar un ajuste")
	}

	if len(input.Lines) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el ajuste debe incluir al menos una linea")
	}

	lines := make([]MovementLineExecutionInput, len(input.Lines))
	for i, l := range input.Lines {
		if l.QuantityDelta == 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de delta no puede ser cero")
		}
		lines[i] = MovementLineExecutionInput{
			VariantID:     l.VariantID,
			QuantityDelta: l.QuantityDelta,
		}
	}

	execInput := MovementExecutionInput{
		ActorID:            input.ActorID,
		ActorRole:          input.ActorRole,
		ActorWarehouseIDs:  input.ActorWarehouseIDs,
		WarehouseID:        input.WarehouseID,
		RequiredPermission: identitydomain.PermissionRegisterAdjustment,
		DocumentType:       domain.MovementTypeAjuste,
		ReasonCode:         input.ReasonCode,
		ReferenceText:      input.ReferenceText,
		Observations:       input.Observations,
		Lines:              lines,
		IdempotencyKey:     input.IdempotencyKey,
		Endpoint:           input.Endpoint,
		RequestHash:        input.RequestHash,
		IPAddress:          input.IPAddress,
		UserAgent:          input.UserAgent,
		BeforePersistHook: func(ctx context.Context, txRepo InventoryTxRepository, params MovementHookParams) error {
			// Hook de evaluación de stock mínimo: cruces ascendentes y descendentes
			variantIDs := make([]uuid.UUID, 0, len(params.CanonicalKeys))
			for _, k := range params.CanonicalKeys {
				variantIDs = append(variantIDs, k.VariantID)
			}
			minStocks, err := txRepo.GetMinStocks(ctx, input.WarehouseID, variantIDs)
			if err != nil {
				return err
			}

			for _, k := range params.CanonicalKeys {
				initialBal := params.Balances[k].CurrentStock
				delta := params.Consolidated[k]
				finalBal := initialBal + delta

				// Regularización automática de stock negativo si el saldo pasa a >= 0
				if initialBal < 0 && finalBal >= 0 {
					negDedupKey := domain.DedupKeyNegativeStock(input.WarehouseID, k.VariantID)
					if err := txRepo.ResolveAlert(ctx, negDedupKey); err != nil {
						return err
					}
					payload, err := json.Marshal(map[string]any{
						"warehouse_id": input.WarehouseID,
						"variant_id":   k.VariantID,
						"final_stock":  finalBal,
					})
					if err != nil {
						return err
					}
					regDedupKey := domain.DedupKeyRegularizedStock(input.WarehouseID, k.VariantID)
					if err := txRepo.CreateOutboxEvent(ctx, "inventory.stock_regularized", regDedupKey, payload); err != nil {
						return err
					}
				}

				if minStock, ok := minStocks[k.VariantID]; ok {

					// Cruce descendente
					if initialBal >= minStock && finalBal < minStock {
						minDedupKey := domain.DedupKeyMinStock(input.WarehouseID, k.VariantID)
						payload, err := json.Marshal(map[string]any{
							"warehouse_id":  input.WarehouseID,
							"variant_id":    k.VariantID,
							"current_stock": finalBal,
							"min_stock":     minStock,
						})
						if err != nil {
							return err
						}
						if err := txRepo.CreateAlert(ctx, "min_stock", minDedupKey, "warning", payload); err != nil {
							return err
						}
						if err := txRepo.CreateOutboxEvent(ctx, "inventory.min_stock_exceeded", minDedupKey, payload); err != nil {
							return err
						}
					}

					// Cruce ascendente (resolución de alerta previa)
					if initialBal < minStock && finalBal >= minStock {
						minDedupKey := domain.DedupKeyMinStock(input.WarehouseID, k.VariantID)
						if err := txRepo.ResolveAlert(ctx, minDedupKey); err != nil {
							return err
						}
					}
				}
			}
			return nil
		},
	}

	res, err := uc.executor.Execute(ctx, execInput)
	if err != nil {
		return nil, err
	}

	return &RegisterAdjustmentResult{
		DocumentID:     res.DocumentID,
		Replayed:       res.Replayed,
		ResponseStatus: res.ResponseStatus,
		TotalLines:     res.TotalLines,
		CreatedAt:      res.CreatedAt,
	}, nil
}
