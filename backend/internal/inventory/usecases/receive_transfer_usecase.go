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

type ReceiveTransferLineInput struct {
	TransferLineID        *uuid.UUID `json:"transfer_line_id,omitempty"`
	VariantID             uuid.UUID  `json:"variant_id,omitempty"`
	QuantityReceived      int        `json:"quantity_received"`
	DifferenceReason      *string    `json:"difference_reason"`
	DifferenceObservation string     `json:"difference_observation"`
}

type ReceiveTransferInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	TransferID        uuid.UUID
	Lines             []ReceiveTransferLineInput
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type ReceiveTransferResult struct {
	TransferID             uuid.UUID `json:"transfer_id"`
	ReceiveDocumentID      uuid.UUID `json:"receive_document_id"`
	OriginWarehouseID      uuid.UUID `json:"origin_warehouse_id"`
	DestinationWarehouseID uuid.UUID `json:"destination_warehouse_id"`
	Status                 string    `json:"status"`
	HasDifferences         bool      `json:"has_differences"`
	ReceivedAt             time.Time `json:"received_at"`
	Replayed               bool      `json:"-"`
}

type ReceiveTransferUseCase struct {
	repo  InventoryRepository
	clock clock.Clock
}

func NewReceiveTransferUseCase(repo InventoryRepository, clk clock.Clock) *ReceiveTransferUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &ReceiveTransferUseCase{
		repo:  repo,
		clock: clk,
	}
}

func (uc *ReceiveTransferUseCase) Execute(ctx context.Context, input ReceiveTransferInput) (*ReceiveTransferResult, error) {
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionRegisterTransfer) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	if input.TransferID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "transfer_id es requerido")
	}

	now := uc.clock.Now().UTC()
	var result ReceiveTransferResult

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
					return fmt.Errorf("error deserializando respuesta idempotente de recepcion: %w", err)
				}
				result.Replayed = true
				return nil
			}
		}

		// Bloqueo exclusivo de fila de la transferencia (anti-race condition Receive vs Cancel)
		transfer, err := txRepo.GetTransferForUpdate(ctx, input.TransferID)
		if err != nil {
			return err
		}
		if transfer == nil {
			return apperrors.New(apperrors.CodeNotFound)
		}

		// Validar estado previo
		if transfer.Status == domain.TransferStatusRecibida || transfer.Status == domain.TransferStatusAnulada {
			return apperrors.New(apperrors.CodeInvalidTransition)
		}
		if transfer.Status != domain.TransferStatusDespachada {
			return apperrors.New(apperrors.CodeInvalidTransition)
		}

		// Validar alcance de sede destino
		if !identitydomain.IsGlobalRole(input.ActorRole) {
			inScope := false
			for _, wID := range input.ActorWarehouseIDs {
				if wID == transfer.DestinationWarehouseID {
					inScope = true
					break
				}
			}
			if !inScope {
				return apperrors.New(apperrors.CodeWarehouseOutOfScope)
			}
		}

		// Construir ítems de dominio para validar cantidades y motivos de diferencia
		domainItems := make([]domain.ReceiveLineItem, len(input.Lines))
		for i, l := range input.Lines {
			variantID := l.VariantID
			if variantID == uuid.Nil && l.TransferLineID != nil {
				for _, tl := range transfer.Lines {
					if tl.ID == *l.TransferLineID {
						variantID = tl.VariantID
						break
					}
				}
			}

			var diffReason *domain.DifferenceReason
			if l.DifferenceReason != nil && *l.DifferenceReason != "" {
				r := domain.DifferenceReason(*l.DifferenceReason)
				diffReason = &r
			}
			domainItems[i] = domain.ReceiveLineItem{
				VariantID:             variantID,
				QuantityReceived:      l.QuantityReceived,
				DifferenceReason:      diffReason,
				DifferenceObservation: l.DifferenceObservation,
			}
		}

		if err := transfer.ValidateReceive(domainItems); err != nil {
			switch err {
			case domain.ErrDifferenceReasonRequired:
				return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "debe especificar el motivo de diferencia (faltante o danado) cuando lo recibido es menor a lo despachado")
			case domain.ErrInvalidDifferenceReason:
				return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el motivo de diferencia debe ser 'faltante' o 'danado'")
			case domain.ErrUnexpectedDifferenceReason:
				return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "no debe especificar motivo de diferencia cuando se recibe la cantidad completa")
			case domain.ErrInvalidQuantityReceived:
				return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad recibida no puede ser negativa ni mayor a la despachada")
			default:
				return apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
			}
		}

		// Bloqueo canónico de saldos en la sede destino para las variantes que reciben > 0
		consolidated := make(map[domain.StockKey]int)
		hasDifferences := false

		for _, item := range domainItems {
			if item.QuantityReceived > 0 {
				key := domain.StockKey{VariantID: item.VariantID, WarehouseID: transfer.DestinationWarehouseID}
				consolidated[key] += item.QuantityReceived
			}
		}

		if len(consolidated) > 0 {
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
		}

		// Crear documento de movimiento de recepción en destino
		docID := uuid.New()
		doc := &domain.MovementDocument{
			ID:            docID,
			WarehouseID:   transfer.DestinationWarehouseID,
			DocumentType:  domain.MovementTypeTransferencia,
			ReferenceText: fmt.Sprintf("Recepción de transferencia %s", transfer.ID.String()),
			UserID:        input.ActorID,
			CreatedAt:     now,
		}
		if err := txRepo.CreateMovementDocument(ctx, doc); err != nil {
			return err
		}

		// Crear líneas de movimiento en destino con source_entry_line_id heredado del despacho
		transferLineMap := make(map[uuid.UUID]domain.TransferLine, len(transfer.Lines))
		for _, tl := range transfer.Lines {
			transferLineMap[tl.VariantID] = tl
		}

		var movLines []domain.MovementLine
		updatedTransferLines := make([]domain.TransferLine, len(domainItems))

		for i, item := range domainItems {
			tl := transferLineMap[item.VariantID]
			qtyRec := item.QuantityReceived
			tl.QuantityReceived = &qtyRec
			tl.DifferenceReason = item.DifferenceReason
			tl.DifferenceObservation = item.DifferenceObservation
			updatedTransferLines[i] = tl

			if item.QuantityReceived < tl.QuantityDispatched {
				hasDifferences = true
			}

			if item.QuantityReceived > 0 {
				movLines = append(movLines, domain.MovementLine{
					ID:                uuid.New(),
					DocumentID:        docID,
					VariantID:         item.VariantID,
					WarehouseID:       transfer.DestinationWarehouseID,
					QuantityDelta:     item.QuantityReceived,
					SourceEntryLineID: tl.SourceMovementLineID, // Vinculo de costo por referencia
					CreatedAt:         now,
				})
			}
		}

		if len(movLines) > 0 {
			if err := txRepo.CreateMovementLines(ctx, movLines); err != nil {
				return err
			}
		}

		// Actualizar líneas y estado de la transferencia
		if err := txRepo.UpdateTransferLinesReceived(ctx, transfer.ID, updatedTransferLines); err != nil {
			return err
		}

		if err := txRepo.UpdateTransferStatus(ctx, transfer.ID, domain.TransferStatusRecibida, &docID, input.ActorID, now); err != nil {
			return err
		}

		// Si hubo diferencias, crear alerta
		if hasDifferences {
			alertPayload, _ := json.Marshal(map[string]any{
				"transfer_id": transfer.ID,
				"message":     "Recepción con diferencias (faltante/dañado)",
			})
			_ = txRepo.CreateAlert(ctx, "diferencia_transferencia", transfer.ID.String(), "warning", alertPayload)
		}

		// Auditoría
		actorID := input.ActorID
		destWH := transfer.DestinationWarehouseID
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      "receive_transfer",
			ActorID:     &actorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "transfer",
			EntityID:    transfer.ID.String(),
			WarehouseID: &destWH,
			NewData: map[string]any{
				"status":          string(domain.TransferStatusRecibida),
				"has_differences": hasDifferences,
			},
			CreatedAt: now,
		}
		if err := txRepo.CreateAuditLog(ctx, auditEntry); err != nil {
			return err
		}

		result = ReceiveTransferResult{
			TransferID:             transfer.ID,
			ReceiveDocumentID:      docID,
			OriginWarehouseID:      transfer.OriginWarehouseID,
			DestinationWarehouseID: transfer.DestinationWarehouseID,
			Status:                 string(domain.TransferStatusRecibida),
			HasDifferences:         hasDifferences,
			ReceivedAt:             now,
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
