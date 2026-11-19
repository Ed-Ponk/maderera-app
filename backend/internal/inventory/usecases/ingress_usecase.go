package usecases

import (
	"context"
	"time"

	"github.com/google/uuid"

	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/platform/clock"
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
	DocumentID     uuid.UUID
	Replayed       bool
	ResponseStatus int
	TotalLines     int
	CreatedAt      time.Time
}

type RegisterIngressUseCase struct {
	executor *MovementExecutor
}

func NewRegisterIngressUseCase(repo InventoryRepository, clk clock.Clock) *RegisterIngressUseCase {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	return &RegisterIngressUseCase{
		executor: NewMovementExecutor(repo, clk),
	}
}

func (uc *RegisterIngressUseCase) Execute(ctx context.Context, input RegisterIngressInput) (*RegisterIngressResult, error) {
	lines := make([]MovementLineExecutionInput, len(input.Lines))
	for i, l := range input.Lines {
		if l.Quantity <= 0 {
			return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "la cantidad de ingreso debe ser un entero positivo")
		}
		lines[i] = MovementLineExecutionInput{
			VariantID:     l.VariantID,
			QuantityDelta: l.Quantity, // Positivo para ingreso
		}
	}

	execInput := MovementExecutionInput{
		ActorID:            input.ActorID,
		ActorRole:          input.ActorRole,
		ActorWarehouseIDs:  input.ActorWarehouseIDs,
		WarehouseID:        input.WarehouseID,
		RequiredPermission: identitydomain.PermissionRegisterIngress,
		DocumentType:       domain.MovementTypeIngreso,
		ReasonCode:         input.ReasonCode,
		EntryDate:          input.EntryDate,
		Supplier:           input.Supplier,
		ReferenceText:      input.ReferenceText,
		Observations:       input.Observations,
		Lines:              lines,
		IdempotencyKey:     input.IdempotencyKey,
		Endpoint:           input.Endpoint,
		RequestHash:        input.RequestHash,
		IPAddress:          input.IPAddress,
		UserAgent:          input.UserAgent,
		BeforePersistHook: func(ctx context.Context, txRepo InventoryTxRepository, params MovementHookParams) error {
			// Rearmado de alerta de stock mínimo al superar o igualar el umbral (cruce ascendente)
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
					if initialBal < minStock && finalBal >= minStock {
						minDedupKey := domain.DedupKeyMinStock(input.WarehouseID, k.VariantID)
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

	return &RegisterIngressResult{
		DocumentID:     res.DocumentID,
		Replayed:       res.Replayed,
		ResponseStatus: res.ResponseStatus,
		TotalLines:     res.TotalLines,
		CreatedAt:      res.CreatedAt,
	}, nil
}
