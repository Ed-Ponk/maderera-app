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

type RegisterExitInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
	ReasonCode        string
	ReferenceText     string
	Observations      string
	Lines             []LineItemInput
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type RegisterExitResult struct {
	DocumentID       uuid.UUID
	Replayed         bool
	ResponseStatus   int
	TotalLines       int
	HasUnstockedExit bool
	CreatedAt        time.Time
}

type RegisterExitUseCase struct {
	executor *MovementExecutor
}

func NewRegisterExitUseCase(repo InventoryRepository, clk clock.Clock) *RegisterExitUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &RegisterExitUseCase{
		executor: NewMovementExecutor(repo, clk),
	}
}

func (uc *RegisterExitUseCase) Execute(ctx context.Context, input RegisterExitInput) (*RegisterExitResult, error) {
	lines := make([]MovementLineExecutionInput, len(input.Lines))
	for i, l := range input.Lines {
		if l.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de salida debe ser un entero positivo")
		}
		lines[i] = MovementLineExecutionInput{
			VariantID:     l.VariantID,
			QuantityDelta: -l.Quantity, // Negativo para salida
		}
	}

	execInput := MovementExecutionInput{
		ActorID:            input.ActorID,
		ActorRole:          input.ActorRole,
		ActorWarehouseIDs:  input.ActorWarehouseIDs,
		WarehouseID:        input.WarehouseID,
		RequiredPermission: identitydomain.PermissionRegisterExit,
		DocumentType:       domain.MovementTypeSalida,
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
			// A. Evaluación secuencial de líneas sin stock (IsUnstockedExit)
			linesByVariant := make(map[uuid.UUID][]*domain.MovementLine)
			for i := range params.DomainLines {
				linesByVariant[params.DomainLines[i].VariantID] = append(linesByVariant[params.DomainLines[i].VariantID], &params.DomainLines[i])
			}

			hasUnstocked := false
			for vID, vLines := range linesByVariant {
				key := domain.StockKey{VariantID: vID, WarehouseID: input.WarehouseID}
				initialStock := params.Balances[key].CurrentStock
				if _, err := domain.MarkUnstockedLines(vLines, initialStock, params.AllowNegative); err != nil {
					return apperrors.NewWithMessage(apperrors.CodeInsufficientStock, err.Error())
				}
				for _, l := range vLines {
					if l.IsUnstockedExit {
						hasUnstocked = true
					}
				}
			}

			// B. Validación de observación de salida sin stock:
			// Si la salida provocó o profundizó stock negativo, exige observación obligatoria.
			if hasUnstocked {
				if strings.TrimSpace(params.Doc.Observations) == "" {
					return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la observacion es obligatoria para salidas sin stock")
				}

				// Emitir alerta visible y outbox por salida en descubierto (propagando errores)
				for vID, vLines := range linesByVariant {
					for _, l := range vLines {
						if l.IsUnstockedExit {
							dedupKey := domain.DedupKeyNegativeStock(input.WarehouseID, vID)
							payload, err := json.Marshal(map[string]any{
								"document_id":  params.Doc.ID,
								"warehouse_id": input.WarehouseID,
								"variant_id":   vID,
								"quantity":     -l.QuantityDelta,
							})
							if err != nil {
								return err
							}
							if err := txRepo.CreateAlert(ctx, "negative_stock", dedupKey, "warning", payload); err != nil {
								return err
							}
							if err := txRepo.CreateOutboxEvent(ctx, "inventory.negative_stock", dedupKey, payload); err != nil {
								return err
							}
							break
						}
					}
				}
			}

			// C. Cruce descendente de stock mínimo (propagando errores)
			variantIDs := make([]uuid.UUID, 0, len(params.CanonicalKeys))
			for _, k := range params.CanonicalKeys {
				variantIDs = append(variantIDs, k.VariantID)
			}
			minStocks, err := txRepo.GetMinStocks(ctx, input.WarehouseID, variantIDs)
			if err != nil {
				return err
			}

			for _, k := range params.CanonicalKeys {
				if minStock, ok := minStocks[k.VariantID]; ok {
					initialBal := params.Balances[k].CurrentStock
					delta := params.Consolidated[k]
					finalBal := initialBal + delta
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
				}
			}

			return nil
		},
	}

	res, err := uc.executor.Execute(ctx, execInput)
	if err != nil {
		return nil, err
	}

	return &RegisterExitResult{
		DocumentID:       res.DocumentID,
		Replayed:         res.Replayed,
		ResponseStatus:   res.ResponseStatus,
		TotalLines:       res.TotalLines,
		HasUnstockedExit: res.HasUnstockedExit,
		CreatedAt:        res.CreatedAt,
	}, nil
}
