package usecases

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/inventory/domain"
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
	TotalLines       int
	HasUnstockedExit bool
	CreatedAt        time.Time
}

type RegisterExitUseCase struct {
	repo InventoryRepository
}

func NewRegisterExitUseCase(repo InventoryRepository) *RegisterExitUseCase {
	return &RegisterExitUseCase{repo: repo}
}

func (uc *RegisterExitUseCase) Execute(ctx context.Context, input RegisterExitInput) (*RegisterExitResult, error) {
	// 1. Verificación de permisos de rol ANTES de abrir transacción
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" && input.ActorRole != "ventas" && input.ActorRole != "encargado" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Verificación de alcance por sede ANTES de abrir transacción
	if input.ActorRole != "dueño" {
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
	active, err := uc.repo.IsWarehouseActive(ctx, input.WarehouseID)
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "la sede no existe o se encuentra inactiva")
	}

	// 4. Verificación y carga del motivo de movimiento
	reason, err := uc.repo.GetReasonByCode(ctx, input.ReasonCode)
	if err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, fmt.Sprintf("motivo '%s' no encontrado", input.ReasonCode))
	}

	// 5. Construcción y validación de entidad documento
	docID := uuid.New()
	now := time.Now().UTC()

	doc := domain.MovementDocument{
		ID:            docID,
		WarehouseID:   input.WarehouseID,
		DocumentType:  domain.MovementTypeSalida,
		ReasonID:      &reason.ID,
		ReferenceText: strings.TrimSpace(input.ReferenceText),
		Observations:  strings.TrimSpace(input.Observations),
		UserID:        input.ActorID,
		CreatedAt:     now,
	}

	if err := doc.Validate(reason); err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	// 6. Construcción y validación de líneas de salida
	if len(input.Lines) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el documento de salida debe incluir al menos una linea")
	}

	domainLines := make([]domain.MovementLine, len(input.Lines))
	for i, l := range input.Lines {
		if l.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de salida debe ser un entero positivo")
		}
		mLine := domain.MovementLine{
			ID:            uuid.New(),
			DocumentID:    docID,
			VariantID:     l.VariantID,
			WarehouseID:   input.WarehouseID,
			QuantityDelta: -l.Quantity, // Negativo para salida
			CreatedAt:     now,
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

	// 8. Ejecución transaccional atómica
	var result RegisterExitResult
	txErr := uc.repo.ExecuteTransaction(ctx, func(txRepo InventoryTxRepository) error {
		// 8.1 Idempotencia: reserva en idempotency_keys dentro de la transacción (bloqueo por fila nativo)
		if input.IdempotencyKey != "" {
			rec, err := txRepo.ReserveIdempotency(ctx, input.ActorID, input.Endpoint, input.IdempotencyKey, input.RequestHash)
			if err != nil {
				return err
			}
			if rec != nil && rec.ResponseStatus != 0 {
				if rec.RequestHash != input.RequestHash {
					return apperrors.NewWithMessage(apperrors.CodeIdempotencyHashMismatch, "idempotency key reused with different request payload")
				}
				var saved RegisterExitResult
				_ = json.Unmarshal(rec.ResponseBody, &saved)
				saved.Replayed = true
				result = saved
				return nil
			}
		}

		// 8.2 Protocolo de bloqueo:
		// Paso A: Crear filas faltantes en orden canónico
		if err := txRepo.EnsureStockBalanceRows(ctx, canonicalKeys); err != nil {
			return err
		}

		// Paso B: Bloquear fila por fila en orden canónico (FOR UPDATE)
		balances, err := txRepo.LockStockBalances(ctx, canonicalKeys)
		if err != nil {
			return err
		}

		// 8.3 Configuración de stock negativo de la sede
		allowNegative, err := uc.repo.GetWarehouseAllowNegative(ctx, input.WarehouseID)
		if err != nil {
			return err
		}

		// 8.4 Evaluación secuencial de líneas sin stock (IsUnstockedExit)
		// Agrupar punteros de líneas por variante para evaluar su drenaje progresivo
		linesByVariant := make(map[uuid.UUID][]*domain.MovementLine)
		for i := range domainLines {
			linesByVariant[domainLines[i].VariantID] = append(linesByVariant[domainLines[i].VariantID], &domainLines[i])
		}

		hasUnstocked := false
		for vID, vLines := range linesByVariant {
			key := domain.StockKey{VariantID: vID, WarehouseID: input.WarehouseID}
			initialStock := balances[key].CurrentStock
			if _, err := domain.MarkUnstockedLines(vLines, initialStock, allowNegative); err != nil {
				return apperrors.NewWithMessage(apperrors.CodeInsufficientStock, err.Error())
			}
			for _, l := range vLines {
				if l.IsUnstockedExit {
					hasUnstocked = true
				}
			}
		}

		// 8.5 Regla de negocio para salida sin stock:
		// El documento permite stock negativo por sede para cualquier rol que registre salidas,
		// siempre que la sede lo tenga habilitado (allowNegative=true) y se incluya observación obligatoria.
		if hasUnstocked {
			if strings.TrimSpace(doc.Observations) == "" {
				return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la observacion es obligatoria para salidas sin stock")
			}
		}

		// 8.6 Aplicación atómica de saldos consolidados en memoria (validación en dos fases)
		if err := domain.VerifyAndApplyConsolidatedStock(balances, consolidated, allowNegative, now); err != nil {
			return apperrors.NewWithMessage(apperrors.CodeInsufficientStock, err.Error())
		}

		// 8.7 Persistencia de saldos
		for _, key := range canonicalKeys {
			bal := balances[key]
			if err := txRepo.UpdateStockBalance(ctx, key.VariantID, key.WarehouseID, bal.CurrentStock, now); err != nil {
				return err
			}
		}

		// 8.8 Persistencia inmutable de documento y líneas
		if err := txRepo.CreateMovementDocument(ctx, &doc); err != nil {
			return err
		}
		if err := txRepo.CreateMovementLines(ctx, domainLines); err != nil {
			return err
		}

		// 8.9 Si hubo salida sin stock, emitir alerta visible y evento outbox
		if hasUnstocked {
			for vID, vLines := range linesByVariant {
				for _, l := range vLines {
					if l.IsUnstockedExit {
						dedupKey := fmt.Sprintf("negative_stock:%s:%s", input.WarehouseID, vID)
						payload, _ := json.Marshal(map[string]any{
							"document_id":  docID,
							"warehouse_id": input.WarehouseID,
							"variant_id":   vID,
							"quantity":     -l.QuantityDelta,
						})
						_ = txRepo.CreateAlert(ctx, "negative_stock", dedupKey, "warning", payload)
						_ = txRepo.CreateOutboxEvent(ctx, "inventory.negative_stock", dedupKey, payload)
						break
					}
				}
			}
		}

		// 8.10 Cruce descendente de stock mínimo (alerta visible al caer bajo el umbral configurado)
		variantIDs := make([]uuid.UUID, 0, len(canonicalKeys))
		for _, k := range canonicalKeys {
			variantIDs = append(variantIDs, k.VariantID)
		}
		minStocks, err := txRepo.GetMinStocks(ctx, input.WarehouseID, variantIDs)
		if err == nil && len(minStocks) > 0 {
			for _, k := range canonicalKeys {
				if minStock, ok := minStocks[k.VariantID]; ok {
					finalBal := balances[k].CurrentStock
					delta := consolidated[k]
					initialBal := finalBal - delta // delta es negativo en salida
					// Cruce descendente estricto: estaba por encima o igual y desciende por debajo
					if initialBal >= minStock && finalBal < minStock {
						minDedupKey := fmt.Sprintf("min_stock:%s:%s", input.WarehouseID, k.VariantID)
						payload, _ := json.Marshal(map[string]any{
							"warehouse_id":  input.WarehouseID,
							"variant_id":    k.VariantID,
							"current_stock": finalBal,
							"min_stock":     minStock,
						})
						_ = txRepo.CreateAlert(ctx, "min_stock", minDedupKey, "warning", payload)
						_ = txRepo.CreateOutboxEvent(ctx, "inventory.min_stock_exceeded", minDedupKey, payload)
					}
				}
			}
		}

		// 8.11 Auditoría
		actorID := input.ActorID
		warehouseID := doc.WarehouseID
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      "create_exit_document",
			ActorID:     &actorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "movement_document",
			EntityID:    docID.String(),
			WarehouseID: &warehouseID,
			NewData: map[string]any{
				"warehouse_id":  doc.WarehouseID,
				"reason_code":   input.ReasonCode,
				"lines_count":   len(domainLines),
				"has_unstocked": hasUnstocked,
			},
			CreatedAt: now,
		}
		if err := txRepo.CreateAuditLog(ctx, auditEntry); err != nil {
			return err
		}

		// 8.11 Guardar idempotencia
		result = RegisterExitResult{
			DocumentID:       docID,
			Replayed:         false,
			TotalLines:       len(domainLines),
			HasUnstockedExit: hasUnstocked,
			CreatedAt:        now,
		}

		if input.IdempotencyKey != "" {
			body, _ := json.Marshal(result)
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
