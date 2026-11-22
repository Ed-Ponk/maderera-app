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

type LineItemInput struct {
	VariantID uuid.UUID
	Quantity  int
	UnitCost  *string
}

type RegisterIngressInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
	ReasonCode        string
	EntryDate         *time.Time
	Supplier          string
	ReferenceText     string
	Observations      string
	Lines             []LineItemInput
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type RegisterIngressResult struct {
	DocumentID     uuid.UUID
	Replayed       bool
	ResponseStatus int
	TotalLines     int
	CreatedAt      time.Time
}

type RegisterIngressUseCase struct {
	executor *MovementExecutor
}

func NewRegisterIngressUseCase(repo InventoryRepository, clk clock.Clock) *RegisterIngressUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &RegisterIngressUseCase{
		executor: NewMovementExecutor(repo, clk),
	}
}

func (uc *RegisterIngressUseCase) Execute(ctx context.Context, input RegisterIngressInput) (*RegisterIngressResult, error) {
	// 1. Si el actor es encargado de almacén, tiene terminantemente prohibido enviar o registrar costos (422 unit_cost_not_allowed)
	if input.ActorRole == "encargado_almacen" {
		for _, l := range input.Lines {
			if l.UnitCost != nil {
				return nil, apperrors.New(apperrors.CodeUnitCostNotAllowed)
			}
		}
	}

	lines := make([]MovementLineExecutionInput, len(input.Lines))
	for i, l := range input.Lines {
		if l.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de ingreso debe ser un entero positivo")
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
			QuantityDelta: l.Quantity, // Positivo para ingreso
			UnitCost:      parsedCost,
		}
	}

	execInput := MovementExecutionInput{
		ActorID:            input.ActorID,
		ActorRole:          input.ActorRole,
		ActorWarehouseIDs:  input.ActorWarehouseIDs,
		WarehouseID:        input.WarehouseID,
		RequiredPermission: identitydomain.PermissionRegisterIngress,
		DocumentType:       domain.MovementTypeIngreso,
		ReasonCode:         input.ReasonCode,
		EntryDate:          input.EntryDate,
		Supplier:           input.Supplier,
		ReferenceText:      input.ReferenceText,
		Observations:       input.Observations,
		Lines:              lines,
		IdempotencyKey:     input.IdempotencyKey,
		Endpoint:           input.Endpoint,
		RequestHash:        input.RequestHash,
		IPAddress:          input.IPAddress,
		UserAgent:          input.UserAgent,
		BeforePersistHook: func(ctx context.Context, txRepo InventoryTxRepository, params MovementHookParams) error {
			// Rearmado de alerta de stock mínimo al superar o igualar el umbral (cruce ascendente)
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

	return &RegisterIngressResult{
		DocumentID:     res.DocumentID,
		Replayed:       res.Replayed,
		ResponseStatus: res.ResponseStatus,
		TotalLines:     res.TotalLines,
		CreatedAt:      res.CreatedAt,
	}, nil
}
