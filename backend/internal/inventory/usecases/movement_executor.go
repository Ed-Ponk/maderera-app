package usecases

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
)

// MovementExecutionInput encapsula los datos requeridos para procesar cualquier movimiento de inventario
type MovementExecutionInput struct {
	ActorID            uuid.UUID
	ActorRole          string
	ActorWarehouseIDs  []uuid.UUID
	WarehouseID        uuid.UUID
	RequiredPermission identitydomain.Permission
	DocumentType       domain.MovementType
	ReasonCode         string
	EntryDate          *time.Time
	Supplier           string
	ReferenceText      string
	Observations       string
	ReversalOfID       *uuid.UUID
	Lines              []MovementLineExecutionInput
	IdempotencyKey     string
	Endpoint           string
	RequestHash        string
	IPAddress          string
	UserAgent          string

	// BeforePersistHook ejecuta reglas específicas de la operación (ej. salidas sin stock, cruces de stock mínimo)
	BeforePersistHook func(ctx context.Context, txRepo InventoryTxRepository, params MovementHookParams) error
}

type MovementLineExecutionInput struct {
	ID             uuid.UUID
	VariantID      uuid.UUID
	QuantityDelta  int
	ReversesLineID *uuid.UUID
	UnitCost       *big.Rat
}

type MovementHookParams struct {
	Doc           *domain.MovementDocument
	DomainLines   []domain.MovementLine
	CanonicalKeys []domain.StockKey
	Balances      map[domain.StockKey]*domain.StockBalance
	Consolidated  map[domain.StockKey]int
	AllowNegative bool
	Now           time.Time
}

type MovementExecutionResult struct {
	DocumentID       uuid.UUID
	Replayed         bool
	ResponseStatus   int
	TotalLines       int
	HasUnstockedExit bool
	CreatedAt        time.Time
}

// MovementExecutor orquesta el ciclo de vida común de los movimientos de inventario:
// validación de permisos de Fase 2, alcance de sede, motivo, idempotencia nativa,
// protocolo de bloqueo canónico anti-deadlock, actualización por delta y auditoría inmutable.
type MovementExecutor struct {
	repo  InventoryRepository
	clock clock.Clock
}

func NewMovementExecutor(repo InventoryRepository, clk clock.Clock) *MovementExecutor {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &MovementExecutor{
		repo:  repo,
		clock: clk,
	}
}

func (e *MovementExecutor) Execute(ctx context.Context, input MovementExecutionInput) (*MovementExecutionResult, error) {
	// 1. Verificación de permisos de rol desde la matriz autoritativa de Fase 2
	if !identitydomain.HasPermission(input.ActorRole, input.RequiredPermission) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Verificación de alcance por sede ANTES de abrir transacción
	if !identitydomain.IsGlobalRole(input.ActorRole) {
		inScope := false
		for _, wID := range input.ActorWarehouseIDs {
			if wID == input.WarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			return nil, apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	// 3. Verificación de sede activa ANTES de abrir transacción
	active, err := e.repo.IsWarehouseActive(ctx, input.WarehouseID)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "la sede no existe o se encuentra inactiva")
	}

	// 4. Verificación y carga del motivo de movimiento
	reason, err := e.repo.GetReasonByCode(ctx, input.ReasonCode)
	if err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, fmt.Sprintf("motivo '%s' no encontrado", input.ReasonCode))
	}

	// 5. Construcción y validación del documento de dominio
	docID := uuid.New()
	now := e.clock.Now()

	doc := domain.MovementDocument{
		ID:            docID,
		WarehouseID:   input.WarehouseID,
		DocumentType:  input.DocumentType,
		ReasonID:      &reason.ID,
		EntryDate:     input.EntryDate,
		Supplier:      strings.TrimSpace(input.Supplier),
		ReferenceText: strings.TrimSpace(input.ReferenceText),
		Observations:  strings.TrimSpace(input.Observations),
		ReversalOfID:  input.ReversalOfID,
		UserID:        input.ActorID,
		CreatedAt:     now,
	}

	if err := doc.Validate(reason); err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	// 6. Construcción y validación de líneas de movimiento
	if len(input.Lines) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el documento debe incluir al menos una linea")
	}

	domainLines := make([]domain.MovementLine, len(input.Lines))
	for i, l := range input.Lines {
		lineID := l.ID
		if lineID == uuid.Nil {
			lineID = uuid.New()
		}
		mLine := domain.MovementLine{
			ID:             lineID,
			DocumentID:     docID,
			VariantID:      l.VariantID,
			WarehouseID:    input.WarehouseID,
			QuantityDelta:  l.QuantityDelta,
			ReversesLineID: l.ReversesLineID,
			CreatedAt:      now,
		}
		if err := mLine.Validate(&doc); err != nil {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
		}
		domainLines[i] = mLine
	}

	// 7. Consolidación de líneas y orden canónico anti-deadlock
	consolidated, canonicalKeys, err := domain.ConsolidateLines(domainLines)
	if err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	// 8. Ejecución en transacción atómica
	var result MovementExecutionResult
	txErr := e.repo.ExecuteTransaction(ctx, func(txRepo InventoryTxRepository) error {
		// 8.1 Idempotencia: reserva en idempotency_keys dentro de la transacción
		if input.IdempotencyKey != "" {
			rec, isNew, err := txRepo.ReserveIdempotency(ctx, input.ActorID, input.Endpoint, input.IdempotencyKey, input.RequestHash)
			if err != nil {
				return err
			}
			// Si no es fila nueva (isNew == false), es una colisión de clave existente
			if !isNew {
				if rec.RequestHash != input.RequestHash {
					return apperrors.NewWithMessage(apperrors.CodeIdempotencyHashMismatch, "idempotency key reused with different request payload")
				}
				// Si ya fue completada exitosamente, retornamos el resultado guardado
				if rec.ResponseStatus != 0 {
					var saved MovementExecutionResult
					if err := json.Unmarshal(rec.ResponseBody, &saved); err != nil {
						return fmt.Errorf("error deserializando respuesta guardada de idempotencia: %w", err)
					}
					saved.Replayed = true
					saved.ResponseStatus = rec.ResponseStatus
					result = saved
					return nil
				}
			}
		}

		// 8.2 Persistencia de cabecera de documento (la restricción UNIQUE sobre reversal_of_id serializa reversiones aquí)
		if err := txRepo.CreateMovementDocument(ctx, &doc); err != nil {
			return err
		}

		// 8.3 Protocolo de bloqueo:
		// Paso A: Crear filas faltantes en stock_balances en orden canónico
		if err := txRepo.EnsureStockBalanceRows(ctx, canonicalKeys); err != nil {
			return err
		}

		// Paso B: Bloquear fila por fila en orden canónico (FOR UPDATE)
		balances, err := txRepo.LockStockBalances(ctx, canonicalKeys)
		if err != nil {
			return err
		}

		// 8.4 Configuración de stock negativo leída dentro de la transacción vía txRepo
		allowNegative, err := txRepo.GetWarehouseAllowNegative(ctx, input.WarehouseID)
		if err != nil {
			return err
		}

		// 8.5 Hook específico de la operación (ej. evaluación de sin stock o stock mínimo)
		if input.BeforePersistHook != nil {
			params := MovementHookParams{
				Doc:           &doc,
				DomainLines:   domainLines,
				CanonicalKeys: canonicalKeys,
				Balances:      balances,
				Consolidated:  consolidated,
				AllowNegative: allowNegative,
				Now:           now,
			}
			if err := input.BeforePersistHook(ctx, txRepo, params); err != nil {
				return err
			}
		}

		// 8.6 Aplicación de saldos en memoria (validación consolidada)
		if err := domain.VerifyAndApplyConsolidatedStock(balances, consolidated, allowNegative, now); err != nil {
			return apperrors.NewWithMessage(apperrors.CodeInsufficientStock, err.Error())
		}

		// 8.7 Persistencia de saldos en base de datos mediante UPDATE por delta
		for _, key := range canonicalKeys {
			delta := consolidated[key]
			if err := txRepo.UpdateStockBalanceByDelta(ctx, key.VariantID, key.WarehouseID, delta, now); err != nil {
				return err
			}
		}

		// 8.8 Persistencia de líneas de movimiento
		if err := txRepo.CreateMovementLines(ctx, domainLines); err != nil {
			return err
		}

		// 8.8.1 Persistencia de costos de adquisición asociados
		var lineCosts []domain.MovementLineCost
		for i, l := range input.Lines {
			if l.UnitCost != nil {
				lineCosts = append(lineCosts, domain.MovementLineCost{
					ID:           uuid.New(),
					LineID:       domainLines[i].ID,
					UnitCost:     l.UnitCost,
					RegisteredBy: input.ActorID,
					CreatedAt:    now,
				})
			}
		}
		if len(lineCosts) > 0 {
			if err := txRepo.CreateMovementLineCosts(ctx, lineCosts); err != nil {
				return err
			}
		}

		// 8.9 Auditoría (propaga cualquier error)
		actorID := input.ActorID
		warehouseID := doc.WarehouseID
		actionName := fmt.Sprintf("create_%s_document", string(input.DocumentType))
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      actionName,
			ActorID:     &actorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "movement_document",
			EntityID:    docID.String(),
			WarehouseID: &warehouseID,
			NewData: map[string]any{
				"warehouse_id": doc.WarehouseID,
				"reason_code":  input.ReasonCode,
				"lines_count":  len(domainLines),
			},
			CreatedAt: now,
		}
		if err := txRepo.CreateAuditLog(ctx, auditEntry); err != nil {
			return err
		}

		// 8.9 Guardar idempotencia (solo si la transacción culmina con éxito)
		// NOTA ARQUITECTURAL: Los errores 4xx/5xx nunca se guardan en idempotency_keys
		// porque el ROLLBACK aborta la inserción inicial, permitiendo reintentos limpios.
		hasUnstocked := false
		for _, l := range domainLines {
			if l.IsUnstockedExit {
				hasUnstocked = true
				break
			}
		}

		result = MovementExecutionResult{
			DocumentID:       docID,
			Replayed:         false,
			ResponseStatus:   201,
			TotalLines:       len(domainLines),
			HasUnstockedExit: hasUnstocked,
			CreatedAt:        now,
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
