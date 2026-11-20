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

type DispatchTransferLineInput struct {
	VariantID uuid.UUID `json:"variant_id"`
	Quantity  int       `json:"quantity"`
}

type DispatchTransferInput struct {
	ActorID                uuid.UUID
	ActorRole              string
	ActorWarehouseIDs      []uuid.UUID
	OriginWarehouseID      uuid.UUID
	DestinationWarehouseID uuid.UUID
	Lines                  []DispatchTransferLineInput
	IdempotencyKey         string
	Endpoint               string
	RequestHash            string
	IPAddress              string
	UserAgent              string
}

type DispatchTransferResult struct {
	TransferID             uuid.UUID `json:"transfer_id"`
	DispatchDocumentID     uuid.UUID `json:"dispatch_document_id"`
	OriginWarehouseID      uuid.UUID `json:"origin_warehouse_id"`
	DestinationWarehouseID uuid.UUID `json:"destination_warehouse_id"`
	Status                 string    `json:"status"`
	TotalLines             int       `json:"total_lines"`
	DispatchedAt           time.Time `json:"dispatched_at"`
	Replayed               bool      `json:"-"`
}

type DispatchTransferUseCase struct {
	repo  InventoryRepository
	clock clock.Clock
}

func NewDispatchTransferUseCase(repo InventoryRepository, clk clock.Clock) *DispatchTransferUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &DispatchTransferUseCase{
		repo:  repo,
		clock: clk,
	}
}

func (uc *DispatchTransferUseCase) Execute(ctx context.Context, input DispatchTransferInput) (*DispatchTransferResult, error) {
	// 1. Verificación de permisos y rol (Ventas no puede despachar transferencias)
	if input.ActorRole == "ventas" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionRegisterTransfer) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Verificación de alcance de sede origen
	if !identitydomain.IsGlobalRole(input.ActorRole) {
		inScope := false
		for _, wID := range input.ActorWarehouseIDs {
			if wID == input.OriginWarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	// 3. Validaciones de sedes
	if input.OriginWarehouseID == uuid.Nil || input.DestinationWarehouseID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "las sedes de origen y destino son requeridas")
	}
	if input.OriginWarehouseID == input.DestinationWarehouseID {
		return nil, apperrors.New(apperrors.CodeSameWarehouseTransfer)
	}

	activeOrig, err := uc.repo.IsWarehouseActive(ctx, input.OriginWarehouseID)
	if err != nil {
		return nil, err
	}
	if !activeOrig {
		return nil, apperrors.NewWithMessage(apperrors.CodeWarehouseOutOfScope, "la sede de origen no existe o está inactiva")
	}

	activeDest, err := uc.repo.IsWarehouseActive(ctx, input.DestinationWarehouseID)
	if err != nil {
		return nil, err
	}
	if !activeDest {
		return nil, apperrors.NewWithMessage(apperrors.CodeWarehouseOutOfScope, "la sede de destino no existe o está inactiva")
	}

	if len(input.Lines) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "debe especificar al menos una línea para la transferencia")
	}

	for _, l := range input.Lines {
		if l.VariantID == uuid.Nil {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "variant_id no puede ser vacío")
		}
		if l.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad a despachar debe ser un entero positivo")
		}
	}

	now := uc.clock.Now().UTC()
	var result DispatchTransferResult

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
					return fmt.Errorf("error deserializando respuesta idempotente de despacho: %w", err)
				}
				result.Replayed = true
				return nil
			}
		}

		// Consolidar cantidades por variante y sede origen para bloqueo canónico
		consolidated := make(map[domain.StockKey]int, len(input.Lines))
		for _, l := range input.Lines {
			key := domain.StockKey{VariantID: l.VariantID, WarehouseID: input.OriginWarehouseID}
			consolidated[key] -= l.Quantity // Salida
		}

		canonicalKeys := domain.SortStockKeys(consolidated)
		if err := txRepo.EnsureStockBalanceRows(ctx, canonicalKeys); err != nil {
			return err
		}

		balances, err := txRepo.LockStockBalances(ctx, canonicalKeys)
		if err != nil {
			return err
		}

		allowNegative, err := txRepo.GetWarehouseAllowNegative(ctx, input.OriginWarehouseID)
		if err != nil {
			return err
		}

		// Validar y aplicar descuento de saldo en origen
		if err := domain.VerifyAndApplyConsolidatedStock(balances, consolidated, allowNegative, now); err != nil {
			if err == domain.ErrInsufficientStock {
				return apperrors.New(apperrors.CodeInsufficientStock)
			}
			return err
		}

		for key, delta := range consolidated {
			if err := txRepo.UpdateStockBalanceByDelta(ctx, key.VariantID, key.WarehouseID, delta, now); err != nil {
				return err
			}
		}

		// Crear documento de movimiento en origen
		docID := uuid.New()
		doc := &domain.MovementDocument{
			ID:            docID,
			WarehouseID:   input.OriginWarehouseID,
			DocumentType:  domain.MovementTypeTransferencia,
			ReferenceText: "Despacho de transferencia inter-sedes",
			UserID:        input.ActorID,
			CreatedAt:     now,
		}
		if err := txRepo.CreateMovementDocument(ctx, doc); err != nil {
			return err
		}

		// Crear líneas de movimiento del despacho
		movLines := make([]domain.MovementLine, len(input.Lines))
		transferLines := make([]domain.TransferLine, len(input.Lines))
		transferID := uuid.New()

		for i, l := range input.Lines {
			lineID := uuid.New()
			movLines[i] = domain.MovementLine{
				ID:            lineID,
				DocumentID:    docID,
				VariantID:     l.VariantID,
				WarehouseID:   input.OriginWarehouseID,
				QuantityDelta: -l.Quantity,
				CreatedAt:     now,
			}

			// Buscar source_movement_line_id para resolución de costo por referencia
			sourceLineID, err := txRepo.GetLatestIngressMovementLine(ctx, input.OriginWarehouseID, l.VariantID)
			if err != nil {
				return err
			}

			transferLines[i] = domain.TransferLine{
				ID:                   uuid.New(),
				TransferID:           transferID,
				VariantID:            l.VariantID,
				QuantityDispatched:   l.Quantity,
				SourceMovementLineID: sourceLineID,
				CreatedAt:            now,
			}
		}

		if err := txRepo.CreateMovementLines(ctx, movLines); err != nil {
			return err
		}

		transfer := &domain.Transfer{
			ID:                     transferID,
			OriginWarehouseID:      input.OriginWarehouseID,
			DestinationWarehouseID: input.DestinationWarehouseID,
			Status:                 domain.TransferStatusDespachada,
			DispatchDocumentID:     docID,
			CreatedBy:              input.ActorID,
			DispatchedAt:           now,
			Lines:                  transferLines,
		}

		if err := txRepo.CreateTransfer(ctx, transfer); err != nil {
			return err
		}

		// Auditoría
		actorID := input.ActorID
		origWH := input.OriginWarehouseID
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      "dispatch_transfer",
			ActorID:     &actorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "transfer",
			EntityID:    transferID.String(),
			WarehouseID: &origWH,
			NewData: map[string]any{
				"origin_warehouse_id":      input.OriginWarehouseID,
				"destination_warehouse_id": input.DestinationWarehouseID,
				"lines_count":              len(input.Lines),
				"status":                   string(domain.TransferStatusDespachada),
			},
			CreatedAt: now,
		}
		if err := txRepo.CreateAuditLog(ctx, auditEntry); err != nil {
			return err
		}

		result = DispatchTransferResult{
			TransferID:             transferID,
			DispatchDocumentID:     docID,
			OriginWarehouseID:      input.OriginWarehouseID,
			DestinationWarehouseID: input.DestinationWarehouseID,
			Status:                 string(domain.TransferStatusDespachada),
			TotalLines:             len(input.Lines),
			DispatchedAt:           now,
		}

		if input.IdempotencyKey != "" {
			body, err := json.Marshal(result)
			if err != nil {
				return err
			}
			if err := txRepo.SaveIdempotency(ctx, input.ActorID, input.Endpoint, input.IdempotencyKey, 201, body); err != nil {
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
