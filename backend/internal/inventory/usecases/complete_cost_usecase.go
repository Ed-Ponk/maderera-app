package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
)

type CompleteMovementLineCostInput struct {
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	LineID            uuid.UUID
	UnitCost          string
	IdempotencyKey    string
	Endpoint          string
	RequestHash       string
	IPAddress         string
	UserAgent         string
}

type CompleteMovementLineCostResult struct {
	LineID    uuid.UUID `json:"line_id"`
	UnitCost  string    `json:"unit_cost"`
	CreatedAt time.Time `json:"created_at"`
	Replayed  bool      `json:"-"`
}

type CompleteMovementLineCostUseCase struct {
	repo  InventoryRepository
	clock clock.Clock
}

func NewCompleteMovementLineCostUseCase(repo InventoryRepository, clk clock.Clock) *CompleteMovementLineCostUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &CompleteMovementLineCostUseCase{
		repo:  repo,
		clock: clk,
	}
}

func (uc *CompleteMovementLineCostUseCase) Execute(ctx context.Context, input CompleteMovementLineCostInput) (*CompleteMovementLineCostResult, error) {
	// 1. RBAC: Exclusivo para Dueño y Administrativo (permiso completar_costos)
	if !identitydomain.HasPermission(input.ActorRole, identitydomain.PermissionCompleteCost) {
		return nil, apperrors.New(apperrors.CodeCostCompletionForbidden)
	}

	if input.LineID == uuid.Nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el identificador de línea es obligatorio")
	}

	// 2. Validación de formato de unit_cost: >= 0, max 4 decimales, no notación científica
	rat, err := domain.ValidateAndParseUnitCost(input.UnitCost)
	if err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidUnitCost, err.Error())
	}

	now := uc.clock.Now()
	var result CompleteMovementLineCostResult

	err = uc.repo.ExecuteTransaction(ctx, func(txRepo InventoryTxRepository) error {
		// 3. Control de Idempotencia nativa dentro de la transacción
		if input.IdempotencyKey != "" {
			rec, isNew, err := txRepo.ReserveIdempotency(ctx, input.ActorID, input.Endpoint, input.IdempotencyKey, input.RequestHash)
			if err != nil {
				return err
			}
			if !isNew && rec != nil {
				if rec.RequestHash != input.RequestHash {
					return apperrors.NewWithMessage(apperrors.CodeConflict, "conflicto de idempotencia: el cuerpo de la solicitud difiere del original")
				}
				if err := json.Unmarshal(rec.ResponseBody, &result); err != nil {
					return err
				}
				result.Replayed = true
				return nil
			}
		}

		// 4. Verificación de la línea a costear
		lineInfo, err := txRepo.GetMovementLineForCosting(ctx, input.LineID)
		if err != nil {
			var dErr *apperrors.DomainError
			if errors.As(err, &dErr) && dErr.Code == apperrors.CodeNotFound {
				return apperrors.NewWithMessage(apperrors.CodeNotFound, "la línea de movimiento especificada no existe")
			}
			return err
		}

		// 4.1 Solo se pueden costear líneas de ingreso
		if lineInfo.DocumentType != domain.MovementTypeIngreso {
			return apperrors.New(apperrors.CodeCostNotCompletable)
		}

		// 4.2 No se pueden costear líneas de documentos revertidos
		if lineInfo.IsReversed {
			return apperrors.New(apperrors.CodeCostNotCompletable)
		}

		// 4.3 No se puede sobreescribir un costo ya registrado
		if lineInfo.HasCost {
			return apperrors.New(apperrors.CodeCostAlreadyCompleted)
		}

		// 4.4 Alcance de sede para Administrativo
		if !identitydomain.IsGlobalRole(input.ActorRole) {
			inScope := false
			for _, wID := range input.ActorWarehouseIDs {
				if wID == lineInfo.WarehouseID {
					inScope = true
					break
				}
			}
			if !inScope {
				return apperrors.New(apperrors.CodeWarehouseOutOfScope)
			}
		}

		// 5. Inserción inmutable en movement_line_costs
		costRecord := &domain.MovementLineCost{
			ID:           uuid.New(),
			LineID:       input.LineID,
			UnitCost:     rat,
			RegisteredBy: input.ActorID,
			CreatedAt:    now,
		}
		if err := txRepo.CreateMovementLineCost(ctx, costRecord); err != nil {
			return err
		}

		// 6. Auditoría inmutable con old_data = NULL estricto
		warehouseID := lineInfo.WarehouseID
		costStr := rat.FloatString(4)
		auditEntry := &auditDomain.AuditEntry{
			ID:          uuid.New(),
			Action:      "inventory.cost_completed",
			ActorID:     &input.ActorID,
			ActorRole:   input.ActorRole,
			IPAddress:   input.IPAddress,
			UserAgent:   input.UserAgent,
			EntityType:  "movement_line",
			EntityID:    input.LineID.String(),
			WarehouseID: &warehouseID,
			OldData:     nil, // Estrictamente NULL al no tener costo previo
			NewData: map[string]any{
				"unit_cost": costStr,
			},
			CreatedAt: now,
		}
		if err := txRepo.CreateAuditLog(ctx, auditEntry); err != nil {
			return err
		}

		result = CompleteMovementLineCostResult{
			LineID:    input.LineID,
			UnitCost:  costStr,
			CreatedAt: now,
		}

		// 7. Guardar idempotencia si aplica
		if input.IdempotencyKey != "" {
			respBytes, err := json.Marshal(result)
			if err != nil {
				return err
			}
			if err := txRepo.SaveIdempotency(ctx, input.ActorID, input.Endpoint, input.IdempotencyKey, 200, respBytes); err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return &result, nil
}
