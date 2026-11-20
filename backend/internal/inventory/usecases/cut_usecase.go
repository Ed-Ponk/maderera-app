package usecases

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
)

type CutPieceInput struct {
	VariantID uuid.UUID `json:"variant_id"`
	Quantity  int       `json:"quantity"`
}

type CutInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	WarehouseID       uuid.UUID
	OriginalVariantID uuid.UUID
	Pieces            []CutPieceInput
	WasteReasonID     *uuid.UUID
	WasteReasonCode   string
	WasteObservation  string
	Observations      string
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type CutResult struct {
	DocumentID       uuid.UUID `json:"document_id"`
	CutID            uuid.UUID `json:"cut_id"`
	WarehouseID      uuid.UUID `json:"warehouse_id"`
	HasWaste         bool      `json:"has_waste"`
	WasteAmount      string    `json:"waste_amount,omitempty"`
	TotalPieces      int       `json:"total_pieces"`
	CreatedAt        time.Time `json:"created_at"`
	Replayed         bool      `json:"-"`
}

type CutUseCase struct {
	repo  InventoryRepository
	clock clock.Clock
}

func NewCutUseCase(repo InventoryRepository, clk clock.Clock) *CutUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &CutUseCase{
		repo:  repo,
		clock: clk,
	}
}

func (uc *CutUseCase) Execute(ctx context.Context, input CutInput) (*CutResult, error) {
	// 1. Verificación de permisos y rol (Ventas no puede ejecutar cortes)
	if input.ActorRole == "ventas" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionRegisterCut) {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Verificación de alcance de sede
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

	if input.WarehouseID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id es requerido")
	}
	if input.OriginalVariantID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "original_variant_id es requerido")
	}
	if len(input.Pieces) == 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "debe especificar al menos una pieza resultante (retazo)")
	}

	// 3. Obtener variantes y atributos para validación matemática exacta
	origPiece, err := uc.repo.GetVariantForCut(ctx, input.OriginalVariantID)
	if err != nil {
		return nil, err
	}
	if origPiece == nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeNotFound, "la variante original no existe")
	}
	origPiece.Quantity = 1

	resultingPieces := make([]domain.CutPiece, len(input.Pieces))
	for i, p := range input.Pieces {
		if p.VariantID == uuid.Nil {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "variant_id de pieza resultante no puede ser vacío")
		}
		if p.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de piezas resultantes debe ser mayor a cero")
		}
		piece, err := uc.repo.GetVariantForCut(ctx, p.VariantID)
		if err != nil {
			return nil, err
		}
		if piece == nil {
			return nil, apperrors.NewWithMessage(apperrors.CodeNotFound, fmt.Sprintf("la variante resultante %s no existe", p.VariantID))
		}
		piece.Quantity = p.Quantity
		resultingPieces[i] = *piece
	}

	// 4. Validación dimensional exacta en dominio (big.Rat)
	wasteRat, hasWaste, err := domain.ValidateCut(*origPiece, resultingPieces)
	if err != nil {
		if err == domain.ErrCutVolumeExceeded {
			return nil, apperrors.New(apperrors.CodeCutVolumeExceeded)
		}
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	var wasteReasonID *uuid.UUID
	if hasWaste {
		if input.WasteReasonID != nil && *input.WasteReasonID != uuid.Nil {
			reason, err := uc.repo.GetReasonByID(ctx, *input.WasteReasonID)
			if err != nil {
				return nil, err
			}
			if reason == nil || !reason.IsActive {
				return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el motivo de merma especificado no existe o está inactivo")
			}
			if reason.RequiresObservation && strings.TrimSpace(input.WasteObservation) == "" {
				return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la observación de merma es obligatoria para este motivo")
			}
			wasteReasonID = &reason.ID
		} else if strings.TrimSpace(input.WasteReasonCode) != "" {
			reason, err := uc.repo.GetReasonByCode(ctx, input.WasteReasonCode)
			if err != nil {
				return nil, err
			}
			if reason == nil || !reason.IsActive {
				return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el motivo de merma especificado no existe o está inactivo")
			}
			if reason.RequiresObservation && strings.TrimSpace(input.WasteObservation) == "" {
				return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la observación de merma es obligatoria para este motivo")
			}
			wasteReasonID = &reason.ID
		} else {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el motivo de merma es obligatorio cuando el corte genera merma física")
		}
	}

	now := uc.clock.Now().UTC()
	var result CutResult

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
					return fmt.Errorf("error deserializando respuesta idempotente de corte: %w", err)
				}
				result.Replayed = true
				return nil
			}
		}

		// Consolidar deltas por variante para protocolo de bloqueo canónico
		consolidated := make(map[domain.StockKey]int)
		// Salida de la pieza original (-1)
		origKey := domain.StockKey{VariantID: input.OriginalVariantID, WarehouseID: input.WarehouseID}
		consolidated[origKey] -= 1

		// Entrada de las piezas hijas (+quantity)
		for _, p := range input.Pieces {
			key := domain.StockKey{VariantID: p.VariantID, WarehouseID: input.WarehouseID}
			consolidated[key] += p.Quantity
		}

		canonicalKeys := domain.SortStockKeys(consolidated)
		if err := txRepo.EnsureStockBalanceRows(ctx, canonicalKeys); err != nil {
			return err
		}

		balances, err := txRepo.LockStockBalances(ctx, canonicalKeys)
		if err != nil {
			return err
		}

		allowNegative, err := txRepo.GetWarehouseAllowNegative(ctx, input.WarehouseID)
		if err != nil {
			return err
		}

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

		// Crear documento de corte
		docID := uuid.New()
		cutID := uuid.New()
		doc := &domain.MovementDocument{
			ID:               docID,
			WarehouseID:      input.WarehouseID,
			DocumentType:     domain.MovementTypeCorte,
			CutID:            &cutID,
			WasteReasonID:    wasteReasonID,
			WasteObservation: input.WasteObservation,
			Observations:     input.Observations,
			UserID:           input.ActorID,
			CreatedAt:        now,
		}
		if err := txRepo.CreateMovementDocument(ctx, doc); err != nil {
			return err
		}

		// Crear línea de salida padre
		parentLineID := uuid.New()
		movLines := make([]domain.MovementLine, 1+len(input.Pieces))
		movLines[0] = domain.MovementLine{
			ID:            parentLineID,
			DocumentID:    docID,
			VariantID:     input.OriginalVariantID,
			WarehouseID:   input.WarehouseID,
			QuantityDelta: -1,
			CreatedAt:     now,
		}

		// Crear líneas de entrada hijas con parent_line_id
		totalPieces := 0
		for i, p := range input.Pieces {
			totalPieces += p.Quantity
			movLines[1+i] = domain.MovementLine{
				ID:            uuid.New(),
				DocumentID:    docID,
				VariantID:     p.VariantID,
				WarehouseID:   input.WarehouseID,
				QuantityDelta: p.Quantity,
				ParentLineID:  &parentLineID,
				CreatedAt:     now,
			}
		}

		if err := txRepo.CreateMovementLines(ctx, movLines); err != nil {
			return err
		}

		// Auditoría
		actorID := input.ActorID
		whID := input.WarehouseID
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      "cut_wood",
			ActorID:     &actorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "cut",
			EntityID:    cutID.String(),
			WarehouseID: &whID,
			NewData: map[string]any{
				"document_id": docID,
				"cut_id":      cutID,
				"has_waste":   hasWaste,
			},
			CreatedAt: now,
		}
		if err := txRepo.CreateAuditLog(ctx, auditEntry); err != nil {
			return err
		}

		wasteStr := ""
		if hasWaste && wasteRat != nil {
			wasteStr = wasteRat.FloatString(4)
		}

		result = CutResult{
			DocumentID:  docID,
			CutID:       cutID,
			WarehouseID: input.WarehouseID,
			HasWaste:    hasWaste,
			WasteAmount: wasteStr,
			TotalPieces: totalPieces,
			CreatedAt:   now,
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
