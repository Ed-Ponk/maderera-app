package usecases

import (
	"context"
	"encoding/json"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
)

type ImportOpeningInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
	ReasonCode        string
	Observations      string
	Lines             []LineItemInput
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type ImportOpeningResult struct {
	DocumentID uuid.UUID
	Replayed   bool
	TotalLines int
	CreatedAt  time.Time
}

type ImportOpeningUseCase struct {
	executor *MovementExecutor
}

func NewImportOpeningUseCase(repo InventoryRepository, clk clock.Clock) *ImportOpeningUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &ImportOpeningUseCase{
		executor: NewMovementExecutor(repo, clk),
	}
}

func (uc *ImportOpeningUseCase) Execute(ctx context.Context, input ImportOpeningInput) (*ImportOpeningResult, error) {
	if len(input.Lines) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la apertura debe incluir al menos una linea")
	}

	lines := make([]MovementLineExecutionInput, len(input.Lines))
	variantIDs := make([]uuid.UUID, len(input.Lines))
	for i, l := range input.Lines {
		if l.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de apertura debe ser un entero positivo")
		}
		var parsedCost *big.Rat
		if l.UnitCost != nil && strings.TrimSpace(*l.UnitCost) != "" {
			var err error
			parsedCost, err = domain.ValidateAndParseUnitCost(*l.UnitCost)
			if err != nil {
				return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
			}
		}
		lines[i] = MovementLineExecutionInput{
			VariantID:     l.VariantID,
			QuantityDelta: l.Quantity, // Positivo para entrada de apertura
			UnitCost:      parsedCost,
		}
		variantIDs[i] = l.VariantID
	}

	// Motivo por defecto para apertura si no se especifica
	reasonCode := input.ReasonCode
	if reasonCode == "" {
		reasonCode = "apertura_inventario"
	}

	execInput := MovementExecutionInput{
		ActorID:            input.ActorID,
		ActorRole:          input.ActorRole,
		ActorWarehouseIDs:  input.ActorWarehouseIDs,
		WarehouseID:        input.WarehouseID,
		RequiredPermission: identitydomain.PermissionImportOpening,
		DocumentType:       domain.MovementTypeApertura,
		ReasonCode:         reasonCode,
		Observations:       input.Observations,
		Lines:              lines,
		IdempotencyKey:     input.IdempotencyKey,
		Endpoint:           input.Endpoint,
		RequestHash:        input.RequestHash,
		IPAddress:          input.IPAddress,
		UserAgent:          input.UserAgent,
		BeforePersistHook: func(ctx context.Context, txRepo InventoryTxRepository, params MovementHookParams) error {
			// Bloqueo estricto de apertura duplicada por variante y sede (opening_already_exists)
			hasOpening, err := txRepo.HasOpeningForVariants(ctx, input.WarehouseID, variantIDs)
			if err != nil {
				return err
			}
			if hasOpening {
				return apperrors.NewWithMessage(apperrors.CodeConflict, "opening_already_exists: una o más variantes ya tienen apertura registrada en esta sede")
			}

			// Resolución de alertas de stock mínimo y stock negativo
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

	return &ImportOpeningResult{
		DocumentID: res.DocumentID,
		Replayed:   res.Replayed,
		TotalLines: res.TotalLines,
		CreatedAt:  res.CreatedAt,
	}, nil
}
