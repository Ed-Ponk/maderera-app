package usecases

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
)

type CancelTransferInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	TransferID        uuid.UUID
	Observations      string
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type CancelTransferResult struct {
	TransferID        uuid.UUID `json:"transfer_id"`
	CancelDocumentID  uuid.UUID `json:"cancel_document_id"`
	OriginWarehouseID uuid.UUID `json:"origin_warehouse_id"`
	Status            string    `json:"status"`
	CancelledAt       time.Time `json:"cancelled_at"`
	Replayed          bool      `json:"-"`
}

type CancelTransferUseCase struct {
	repo  InventoryRepository
	clock clock.Clock
}

func NewCancelTransferUseCase(repo InventoryRepository, clk clock.Clock) *CancelTransferUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &CancelTransferUseCase{
		repo:  repo,
		clock: clk,
	}
}

func (uc *CancelTransferUseCase) Execute(ctx context.Context, input CancelTransferInput) (*CancelTransferResult, error) {
	if input.ActorRole == "ventas" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionRegisterTransfer) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	if input.TransferID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "transfer_id es requerido")
	}

	now := uc.clock.Now().UTC()
	var result CancelTransferResult

	txErr := uc.repo.ExecuteTransaction(ctx, func(txRepo InventoryTxRepository) error {
		// Idempotencia transaccional
		if input.IdempotencyKey != "" {
			rec, isNew, err := txRepo.ReserveIdempotency(ctx, input.ActorID, input.Endpoint, input.IdempotencyKey, input.RequestHash)
			if err != nil {
				return err
			}
			if !isNew {
				if rec.RequestHash != input.RequestHash {
					return apperrors.New(apperrors.CodeIdempotencyHashMismatch)
				}
				if err := json.Unmarshal(rec.ResponseBody, &result); err != nil {
					return fmt.Errorf("error deserializando respuesta idempotente de anulacion: %w", err)
				}
				result.Replayed = true
				return nil
			}
		}

		// Bloqueo exclusivo de fila de la transferencia
		transfer, err := txRepo.GetTransferForUpdate(ctx, input.TransferID)
		if err != nil {
			return err
		}
		if transfer == nil {
			return apperrors.New(apperrors.CodeNotFound)
		}

		// Validar estado previo
		if transfer.Status == domain.TransferStatusRecibida {
			return apperrors.New(apperrors.CodeCannotCancelReceivedTransfer)
		}
		if transfer.Status != domain.TransferStatusDespachada {
			return apperrors.New(apperrors.CodeInvalidTransition)
		}

		// Validar alcance sobre la sede origen
		if !identitydomain.IsGlobalRole(input.ActorRole) {
			inScope := false
			for _, wID := range input.ActorWarehouseIDs {
				if wID == transfer.OriginWarehouseID {
					inScope = true
					break
				}
			}
			if !inScope {
				return apperrors.New(apperrors.CodeWarehouseOutOfScope)
			}
		}

		// Restituir stock en la sede origen
		consolidated := make(map[domain.StockKey]int, len(transfer.Lines))
		for _, l := range transfer.Lines {
			key := domain.StockKey{VariantID: l.VariantID, WarehouseID: transfer.OriginWarehouseID}
			consolidated[key] += l.QuantityDispatched // Reversión: suma de vuelta al origen
		}

		canonicalKeys := domain.SortStockKeys(consolidated)
		if err := txRepo.EnsureStockBalanceRows(ctx, canonicalKeys); err != nil {
			return err
		}
		if _, err := txRepo.LockStockBalances(ctx, canonicalKeys); err != nil {
			return err
		}

		for key, delta := range consolidated {
			if err := txRepo.UpdateStockBalanceByDelta(ctx, key.VariantID, key.WarehouseID, delta, now); err != nil {
				return err
			}
		}

		// Crear documento inverso en origen
		docID := uuid.New()
		reversalOfID := transfer.DispatchDocumentID
		doc := &domain.MovementDocument{
			ID:            docID,
			WarehouseID:   transfer.OriginWarehouseID,
			DocumentType:  domain.MovementTypeReversion,
			ReversalOfID:  &reversalOfID,
			ReferenceText: fmt.Sprintf("Anulación de despacho %s", transfer.DispatchDocumentID.String()),
			Observations:  input.Observations,
			UserID:        input.ActorID,
			CreatedAt:     now,
		}
		if err := txRepo.CreateMovementDocument(ctx, doc); err != nil {
			return err
		}

		// Crear líneas inversas en origen
		movLines := make([]domain.MovementLine, len(transfer.Lines))
		for i, l := range transfer.Lines {
			movLines[i] = domain.MovementLine{
				ID:            uuid.New(),
				DocumentID:    docID,
				VariantID:     l.VariantID,
				WarehouseID:   transfer.OriginWarehouseID,
				QuantityDelta: l.QuantityDispatched,
				CreatedAt:     now,
			}
		}
		if err := txRepo.CreateMovementLines(ctx, movLines); err != nil {
			return err
		}

		// Actualizar estado de la transferencia a 'anulada'
		if err := txRepo.UpdateTransferStatus(ctx, transfer.ID, domain.TransferStatusAnulada, &docID, input.ActorID, now); err != nil {
			return err
		}

		// Auditoría
		actorID := input.ActorID
		origWH := transfer.OriginWarehouseID
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      "cancel_transfer",
			ActorID:     &actorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "transfer",
			EntityID:    transfer.ID.String(),
			WarehouseID: &origWH,
			NewData: map[string]any{
				"status": string(domain.TransferStatusAnulada),
			},
			CreatedAt: now,
		}
		if err := txRepo.CreateAuditLog(ctx, auditEntry); err != nil {
			return err
		}

		result = CancelTransferResult{
			TransferID:        transfer.ID,
			CancelDocumentID:  docID,
			OriginWarehouseID: transfer.OriginWarehouseID,
			Status:            string(domain.TransferStatusAnulada),
			CancelledAt:       now,
		}

		if input.IdempotencyKey != "" {
			body, err := json.Marshal(result)
			if err != nil {
				return err
			}
			if err := txRepo.SaveIdempotency(ctx, input.ActorID, input.Endpoint, input.IdempotencyKey, 200, body); err != nil {
				return err
			}
		}

		return nil
	})

	if txErr != nil {
		return nil, txErr
	}

	return &result, nil
}
