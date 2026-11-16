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

type LineItemInput struct {
	VariantID uuid.UUID
	Quantity  int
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
	DocumentID  uuid.UUID
	Replayed    bool
	TotalLines  int
	CreatedAt   time.Time
}

type RegisterIngressUseCase struct {
	repo InventoryRepository
}

func NewRegisterIngressUseCase(repo InventoryRepository) *RegisterIngressUseCase {
	return &RegisterIngressUseCase{repo: repo}
}

func (uc *RegisterIngressUseCase) Execute(ctx context.Context, input RegisterIngressInput) (*RegisterIngressResult, error) {
	// 1. Verificación de permisos de rol ANTES de abrir transacción
	// Ventas no tiene permitido registrar ingresos
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" && input.ActorRole != "encargado" {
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

	// 5. Construcción de entidad de documento de dominio y validación
	docID := uuid.New()
	now := time.Now().UTC()

	doc := domain.MovementDocument{
		ID:            docID,
		WarehouseID:   input.WarehouseID,
		DocumentType:  domain.MovementTypeIngreso,
		ReasonID:      &reason.ID,
		EntryDate:     input.EntryDate,
		Supplier:      strings.TrimSpace(input.Supplier),
		ReferenceText: strings.TrimSpace(input.ReferenceText),
		Observations:  strings.TrimSpace(input.Observations),
		UserID:        input.ActorID,
		CreatedAt:     now,
	}

	if err := doc.Validate(reason); err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	// 6. Construcción y validación de líneas de ingreso
	if len(input.Lines) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el documento debe incluir al menos una linea")
	}

	domainLines := make([]domain.MovementLine, len(input.Lines))
	for i, l := range input.Lines {
		if l.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de ingreso debe ser un entero positivo")
		}
		mLine := domain.MovementLine{
			ID:            uuid.New(),
			DocumentID:    docID,
			VariantID:     l.VariantID,
			WarehouseID:   input.WarehouseID,
			QuantityDelta: l.Quantity, // Positivo para ingreso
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

	// 8. Ejecución en transacción atómica
	var result RegisterIngressResult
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
				// Replay
				var saved RegisterIngressResult
				_ = json.Unmarshal(rec.ResponseBody, &saved)
				saved.Replayed = true
				result = saved
				return nil
			}
		}

		// 8.2 Protocolo de bloqueo:
		// Paso A: Crear filas faltantes de stock_balances en orden canónico
		if err := txRepo.EnsureStockBalanceRows(ctx, canonicalKeys); err != nil {
			return err
		}

		// Paso B: Bloquear fila por fila en orden canónico (FOR UPDATE)
		balances, err := txRepo.LockStockBalances(ctx, canonicalKeys)
		if err != nil {
			return err
		}

		// 8.3 Aplicar mutación atómica en memoria sobre saldos consolidados
		// Para ingreso allowNegative es false (un ingreso suma, nunca empeora saldo)
		if err := domain.VerifyAndApplyConsolidatedStock(balances, consolidated, false, now); err != nil {
			return apperrors.NewWithMessage(apperrors.CodeConflict, err.Error())
		}

		// 8.4 Persistir saldos actualizados
		for _, key := range canonicalKeys {
			bal := balances[key]
			if err := txRepo.UpdateStockBalance(ctx, key.VariantID, key.WarehouseID, bal.CurrentStock, now); err != nil {
				return err
			}
		}

		// 8.5 Persistir documento y líneas
		if err := txRepo.CreateMovementDocument(ctx, &doc); err != nil {
			return err
		}
		if err := txRepo.CreateMovementLines(ctx, domainLines); err != nil {
			return err
		}

		// 8.6 Rearmado de alerta de stock mínimo al superar o igualar el umbral (cruce ascendente)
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
					initialBal := finalBal - delta // delta es positivo en ingreso
					if initialBal < minStock && finalBal >= minStock {
						minDedupKey := fmt.Sprintf("min_stock:%s:%s", input.WarehouseID, k.VariantID)
						_ = txRepo.ResolveAlert(ctx, minDedupKey)
					}
				}
			}
		}

		// 8.7 Auditoría
		actorID := input.ActorID
		warehouseID := doc.WarehouseID
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      "create_ingress_document",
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

		// 8.7 Guardar respuesta de idempotencia
		result = RegisterIngressResult{
			DocumentID: docID,
			Replayed:   false,
			TotalLines: len(domainLines),
			CreatedAt:  now,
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
