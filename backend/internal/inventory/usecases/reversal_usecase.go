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

type RegisterReversalInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	DocumentID        uuid.UUID // ID del documento original a revertir
	ReasonCode        string
	Observations      string
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type RegisterReversalResult struct {
	DocumentID     uuid.UUID
	Replayed       bool
	ResponseStatus int
	TotalLines     int
	CreatedAt      time.Time
}

type RegisterReversalUseCase struct {
	repo     InventoryRepository
	executor *MovementExecutor
}

func NewRegisterReversalUseCase(repo InventoryRepository, clk clock.Clock) *RegisterReversalUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &RegisterReversalUseCase{
		repo:     repo,
		executor: NewMovementExecutor(repo, clk),
	}
}

func (uc *RegisterReversalUseCase) Execute(ctx context.Context, input RegisterReversalInput) (*RegisterReversalResult, error) {
	// 1. Observación obligatoria para toda reversión
	if strings.TrimSpace(input.Observations) == "" {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la observacion es obligatoria para registrar una reversion")
	}

	// 2. Cargar el documento original y sus líneas para verificar integridad completa
	origDoc, origLines, err := uc.repo.GetDocumentWithLines(ctx, input.DocumentID)
	if err != nil {
		return nil, err
	}

	// 3. Reglas de negocio sobre tipo de documento
	// Si el documento ya fue revertido y no se envía IdempotencyKey, se rechaza de inmediato con CodeConflict.
	// Si se envía IdempotencyKey, se delega al ejecutor para permitir que un replay legítimo recupere la respuesta guardada;
	// si es una clave nueva, la restricción UNIQUE de BD (23505) la rechazará garantizando CodeConflict.
	if origDoc.IsReversed && input.IdempotencyKey == "" {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "el documento ya fue revertido previamente")
	}
	if origDoc.DocumentType == domain.MovementTypeReversion || origDoc.ReversalOfID != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "no se puede revertir un documento de reversion")
	}
	if origDoc.DocumentType == domain.MovementTypeTransferencia || origDoc.DocumentType == domain.MovementTypeCorte {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "transferencias y cortes no se revierten por esta via")
	}

	if len(origLines) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el documento original no contiene lineas para revertir")
	}

	// 4. Reversión por documento completo: genera exactamente una línea inversa por cada línea original
	reversalLines := make([]MovementLineExecutionInput, len(origLines))
	for i, l := range origLines {
		origLineID := l.ID
		reversalLines[i] = MovementLineExecutionInput{
			VariantID:      l.VariantID,
			QuantityDelta:  -l.QuantityDelta, // Delta estrictamente opuesto
			ReversesLineID: &origLineID,     // Referencia mandatoria a la línea original
		}
	}

	reasonCode := input.ReasonCode
	if reasonCode == "" {
		reasonCode = "anulacion_error"
	}

	execInput := MovementExecutionInput{
		ActorID:            input.ActorID,
		ActorRole:          input.ActorRole,
		ActorWarehouseIDs:  input.ActorWarehouseIDs,
		WarehouseID:        origDoc.WarehouseID,
		RequiredPermission: identitydomain.PermissionRegisterReversal,
		DocumentType:       domain.MovementTypeReversion,
		ReasonCode:         reasonCode,
		Observations:       input.Observations,
		ReversalOfID:       &origDoc.ID,
		Lines:              reversalLines,
		IdempotencyKey:     input.IdempotencyKey,
		Endpoint:           input.Endpoint,
		RequestHash:        input.RequestHash,
		IPAddress:          input.IPAddress,
		UserAgent:          input.UserAgent,

		// Hook de evaluación de alertas de stock mínimo ante cambios de saldo por reversión
		BeforePersistHook: func(ctx context.Context, txRepo InventoryTxRepository, params MovementHookParams) error {
			variantIDs := make([]uuid.UUID, 0, len(params.CanonicalKeys))
			for _, k := range params.CanonicalKeys {
				variantIDs = append(variantIDs, k.VariantID)
			}
			minStocks, err := txRepo.GetMinStocks(ctx, origDoc.WarehouseID, variantIDs)
			if err != nil {
				return err
			}

			for _, k := range params.CanonicalKeys {
				initialBal := params.Balances[k].CurrentStock
				delta := params.Consolidated[k]
				finalBal := initialBal + delta

				// Regularización automática de stock negativo si el saldo pasa a >= 0
				if initialBal < 0 && finalBal >= 0 {
					negDedupKey := domain.DedupKeyNegativeStock(origDoc.WarehouseID, k.VariantID)
					if err := txRepo.ResolveAlert(ctx, negDedupKey); err != nil {
						return err
					}
					payload, err := json.Marshal(map[string]any{
						"warehouse_id": origDoc.WarehouseID,
						"variant_id":   k.VariantID,
						"final_stock":  finalBal,
					})
					if err != nil {
						return err
					}
					regDedupKey := domain.DedupKeyRegularizedStock(origDoc.WarehouseID, k.VariantID)
					if err := txRepo.CreateOutboxEvent(ctx, "inventory.stock_regularized", regDedupKey, payload); err != nil {
						return err
					}
				}

				if minStock, ok := minStocks[k.VariantID]; ok {

					// Si la reversión disminuye stock por debajo del mínimo (ej. revirtiendo un ingreso)
					if initialBal >= minStock && finalBal < minStock {
						minDedupKey := domain.DedupKeyMinStock(origDoc.WarehouseID, k.VariantID)
						payload, err := json.Marshal(map[string]any{
							"warehouse_id":  origDoc.WarehouseID,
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

					// Si la reversión incrementa stock superando el mínimo (ej. revirtiendo una salida)
					if initialBal < minStock && finalBal >= minStock {
						minDedupKey := domain.DedupKeyMinStock(origDoc.WarehouseID, k.VariantID)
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

	return &RegisterReversalResult{
		DocumentID:     res.DocumentID,
		Replayed:       res.Replayed,
		ResponseStatus: res.ResponseStatus,
		TotalLines:     res.TotalLines,
		CreatedAt:      res.CreatedAt,
	}, nil
}
