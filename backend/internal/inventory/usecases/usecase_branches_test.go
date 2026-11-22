package usecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/internal/inventory/usecases"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
)

// MockInventoryTxRepo implementa InventoryTxRepository para pruebas unitarias de casos de uso.
type MockInventoryTxRepo struct {
	ReserveIdempotencyFn       func(ctx context.Context, userID uuid.UUID, endpoint, key, requestHash string) (*usecases.IdempotencyRecord, bool, error)
	SaveIdempotencyFn          func(ctx context.Context, userID uuid.UUID, endpoint, key string, status int, body []byte) error
	GetWarehouseAllowNegativeFn func(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	EnsureStockBalanceRowsFn   func(ctx context.Context, keys []domain.StockKey) error
	LockStockBalancesFn        func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error)
	UpdateStockBalanceByDeltaFn func(ctx context.Context, variantID, warehouseID uuid.UUID, delta int, updatedAt time.Time) error
	GetMinStocksFn             func(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (map[uuid.UUID]int, error)
	CreateMovementDocumentFn   func(ctx context.Context, doc *domain.MovementDocument) error
	CreateMovementLinesFn      func(ctx context.Context, lines []domain.MovementLine) error
	CreateOutboxEventFn        func(ctx context.Context, eventType, dedupKey string, payload []byte) error
	CreateAlertFn              func(ctx context.Context, alertType, dedupKey, severity string, payload []byte) error
	ResolveAlertFn             func(ctx context.Context, dedupKey string) error
	CreateAuditLogFn           func(ctx context.Context, entry *auditDomain.AuditEntry) error
}

func (m *MockInventoryTxRepo) ReserveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key, requestHash string) (*usecases.IdempotencyRecord, bool, error) {
	if m.ReserveIdempotencyFn != nil {
		return m.ReserveIdempotencyFn(ctx, userID, endpoint, key, requestHash)
	}
	return nil, true, nil
}
func (m *MockInventoryTxRepo) SaveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key string, status int, body []byte) error {
	if m.SaveIdempotencyFn != nil {
		return m.SaveIdempotencyFn(ctx, userID, endpoint, key, status, body)
	}
	return nil
}
func (m *MockInventoryTxRepo) GetWarehouseAllowNegative(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	if m.GetWarehouseAllowNegativeFn != nil {
		return m.GetWarehouseAllowNegativeFn(ctx, warehouseID)
	}
	return false, nil
}
func (m *MockInventoryTxRepo) EnsureStockBalanceRows(ctx context.Context, keys []domain.StockKey) error {
	if m.EnsureStockBalanceRowsFn != nil {
		return m.EnsureStockBalanceRowsFn(ctx, keys)
	}
	return nil
}
func (m *MockInventoryTxRepo) LockStockBalances(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
	if m.LockStockBalancesFn != nil {
		return m.LockStockBalancesFn(ctx, keys)
	}
	now := time.Now()
	res := make(map[domain.StockKey]*domain.StockBalance)
	for _, k := range keys {
		b, _ := domain.NewStockBalance(k.VariantID, k.WarehouseID, 100, now)
		res[k] = b
	}
	return res, nil
}
func (m *MockInventoryTxRepo) UpdateStockBalanceByDelta(ctx context.Context, variantID, warehouseID uuid.UUID, delta int, updatedAt time.Time) error {
	if m.UpdateStockBalanceByDeltaFn != nil {
		return m.UpdateStockBalanceByDeltaFn(ctx, variantID, warehouseID, delta, updatedAt)
	}
	return nil
}
func (m *MockInventoryTxRepo) GetMinStocks(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	if m.GetMinStocksFn != nil {
		return m.GetMinStocksFn(ctx, warehouseID, variantIDs)
	}
	return map[uuid.UUID]int{}, nil
}
func (m *MockInventoryTxRepo) HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error) {
	return false, nil
}
func (m *MockInventoryTxRepo) CreateMovementDocument(ctx context.Context, doc *domain.MovementDocument) error {
	if m.CreateMovementDocumentFn != nil {
		return m.CreateMovementDocumentFn(ctx, doc)
	}
	return nil
}
func (m *MockInventoryTxRepo) CreateMovementLines(ctx context.Context, lines []domain.MovementLine) error {
	if m.CreateMovementLinesFn != nil {
		return m.CreateMovementLinesFn(ctx, lines)
	}
	return nil
}
func (m *MockInventoryTxRepo) CreateOutboxEvent(ctx context.Context, eventType, dedupKey string, payload []byte) error {
	if m.CreateOutboxEventFn != nil {
		return m.CreateOutboxEventFn(ctx, eventType, dedupKey, payload)
	}
	return nil
}
func (m *MockInventoryTxRepo) CreateAlert(ctx context.Context, alertType, dedupKey, severity string, payload []byte) error {
	if m.CreateAlertFn != nil {
		return m.CreateAlertFn(ctx, alertType, dedupKey, severity, payload)
	}
	return nil
}
func (m *MockInventoryTxRepo) ResolveAlert(ctx context.Context, dedupKey string) error {
	if m.ResolveAlertFn != nil {
		return m.ResolveAlertFn(ctx, dedupKey)
	}
	return nil
}
func (m *MockInventoryTxRepo) CreateAuditLog(ctx context.Context, entry *auditDomain.AuditEntry) error {
	if m.CreateAuditLogFn != nil {
		return m.CreateAuditLogFn(ctx, entry)
	}
	return nil
}
func (m *MockInventoryTxRepo) CreateMovementLineCosts(ctx context.Context, costs []domain.MovementLineCost) error {
	return nil
}
func (m *MockInventoryTxRepo) CreateMovementLineCost(ctx context.Context, cost *domain.MovementLineCost) error {
	return nil
}
func (m *MockInventoryTxRepo) GetMovementLineForCosting(ctx context.Context, lineID uuid.UUID) (*domain.MovementLineForCosting, error) {
	return nil, nil
}
func (m *MockInventoryTxRepo) CreateTransfer(ctx context.Context, t *domain.Transfer) error {
	return nil
}
func (m *MockInventoryTxRepo) GetTransferForUpdate(ctx context.Context, id uuid.UUID) (*domain.Transfer, error) {
	return nil, nil
}
func (m *MockInventoryTxRepo) UpdateTransferStatus(ctx context.Context, id uuid.UUID, status domain.TransferStatus, docID *uuid.UUID, userID uuid.UUID, timestamp time.Time) error {
	return nil
}
func (m *MockInventoryTxRepo) UpdateTransferLinesReceived(ctx context.Context, transferID uuid.UUID, lines []domain.TransferLine) error {
	return nil
}
func (m *MockInventoryTxRepo) GetLatestIngressMovementLine(ctx context.Context, warehouseID, variantID uuid.UUID) (*uuid.UUID, error) {
	return nil, nil
}

// MockInventoryRepo implementa InventoryRepository para pruebas unitarias de casos de uso.
type MockInventoryRepo struct {
	TxRepo                    *MockInventoryTxRepo
	IsWarehouseActiveFn       func(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	GetWarehouseAllowNegativeFn func(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	GetReasonByCodeFn         func(ctx context.Context, code string) (*domain.MovementReason, error)
	GetReasonByIDFn           func(ctx context.Context, id uuid.UUID) (*domain.MovementReason, error)
	GetStockByWarehouseFn     func(ctx context.Context, warehouseID uuid.UUID) ([]domain.StockBalance, error)
	GetStockForWarehousesFn   func(ctx context.Context, warehouseIDs []uuid.UUID) ([]domain.StockBalance, error)
	GetDocumentWithLinesFn    func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error)
	GetKardexFn               func(ctx context.Context, filter domain.KardexFilter) ([]domain.KardexEntry, error)
	ListAdjustmentsFn         func(ctx context.Context, warehouseIDs []uuid.UUID, limit, offset int) ([]domain.AdjustmentSummary, error)
	ExecuteReconciliationFn   func(ctx context.Context) ([]usecases.ReconciliationDiscrepancy, error)
	CreateReconciliationAlertFn func(ctx context.Context, warehouseID uuid.UUID, dedupKey string, payload []byte) error
	ExecuteTransactionFn      func(ctx context.Context, fn func(txRepo usecases.InventoryTxRepository) error) error
}

func (m *MockInventoryRepo) IsWarehouseActive(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	if m.IsWarehouseActiveFn != nil {
		return m.IsWarehouseActiveFn(ctx, warehouseID)
	}
	return true, nil
}
func (m *MockInventoryRepo) GetWarehouseAllowNegative(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	if m.GetWarehouseAllowNegativeFn != nil {
		return m.GetWarehouseAllowNegativeFn(ctx, warehouseID)
	}
	return false, nil
}
func (m *MockInventoryRepo) GetReasonByCode(ctx context.Context, code string) (*domain.MovementReason, error) {
	if m.GetReasonByCodeFn != nil {
		return m.GetReasonByCodeFn(ctx, code)
	}
	rID := uuid.New()
	appliesTo := domain.MovementTypeIngreso
	if strings.Contains(code, "reversion") || strings.Contains(code, "anulacion") {
		appliesTo = domain.MovementTypeReversion
	} else if strings.Contains(code, "apertura") {
		appliesTo = domain.MovementTypeApertura
	} else if strings.Contains(code, "ajuste") {
		appliesTo = domain.MovementTypeAjuste
	} else if strings.Contains(code, "salida") {
		appliesTo = domain.MovementTypeSalida
	}
	return &domain.MovementReason{ID: rID, Code: code, Name: code, AppliesTo: appliesTo, IsActive: true}, nil
}
func (m *MockInventoryRepo) GetReasonByID(ctx context.Context, id uuid.UUID) (*domain.MovementReason, error) {
	if m.GetReasonByIDFn != nil {
		return m.GetReasonByIDFn(ctx, id)
	}
	return &domain.MovementReason{ID: id, Code: "motivo", Name: "Motivo", AppliesTo: domain.MovementTypeIngreso, IsActive: true}, nil
}
func (m *MockInventoryRepo) GetStockByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]domain.StockBalance, error) {
	if m.GetStockByWarehouseFn != nil {
		return m.GetStockByWarehouseFn(ctx, warehouseID)
	}
	return nil, nil
}
func (m *MockInventoryRepo) GetStockForWarehouses(ctx context.Context, warehouseIDs []uuid.UUID) ([]domain.StockBalance, error) {
	if m.GetStockForWarehousesFn != nil {
		return m.GetStockForWarehousesFn(ctx, warehouseIDs)
	}
	return nil, nil
}
func (m *MockInventoryRepo) GetDocumentWithLines(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
	if m.GetDocumentWithLinesFn != nil {
		return m.GetDocumentWithLinesFn(ctx, docID)
	}
	return nil, nil, nil
}
func (m *MockInventoryRepo) GetKardex(ctx context.Context, filter domain.KardexFilter) ([]domain.KardexEntry, error) {
	if m.GetKardexFn != nil {
		return m.GetKardexFn(ctx, filter)
	}
	return []domain.KardexEntry{}, nil
}
func (m *MockInventoryRepo) ListAdjustments(ctx context.Context, warehouseIDs []uuid.UUID, limit, offset int) ([]domain.AdjustmentSummary, error) {
	if m.ListAdjustmentsFn != nil {
		return m.ListAdjustmentsFn(ctx, warehouseIDs, limit, offset)
	}
	return []domain.AdjustmentSummary{}, nil
}
func (m *MockInventoryRepo) ExecuteReconciliation(ctx context.Context) ([]usecases.ReconciliationDiscrepancy, error) {
	if m.ExecuteReconciliationFn != nil {
		return m.ExecuteReconciliationFn(ctx)
	}
	return nil, nil
}
func (m *MockInventoryRepo) CreateReconciliationAlert(ctx context.Context, warehouseID uuid.UUID, dedupKey string, payload []byte) error {
	if m.CreateReconciliationAlertFn != nil {
		return m.CreateReconciliationAlertFn(ctx, warehouseID, dedupKey, payload)
	}
	return nil
}
func (m *MockInventoryRepo) GetPendingCosts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, cursorSeq int64, limit int) ([]domain.PendingCostItem, *int64, error) {
	return []domain.PendingCostItem{}, nil, nil
}
func (m *MockInventoryRepo) GetOpeningPendingCosts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, cursorSeq int64, limit int) ([]domain.PendingCostItem, *int64, error) {
	return []domain.PendingCostItem{}, nil, nil
}
func (m *MockInventoryRepo) HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error) {
	return false, nil
}
func (m *MockInventoryRepo) GetUnregularizedStock(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID) ([]domain.UnregularizedStockItem, error) {
	return []domain.UnregularizedStockItem{}, nil
}
func (m *MockInventoryRepo) GetMovementLineForCosting(ctx context.Context, lineID uuid.UUID) (*domain.MovementLineForCosting, error) {
	return nil, nil
}
func (m *MockInventoryRepo) GetTransferByID(ctx context.Context, id uuid.UUID) (*domain.Transfer, error) {
	return nil, nil
}
func (m *MockInventoryRepo) ListTransfers(ctx context.Context, warehouseID *uuid.UUID, status *domain.TransferStatus, limit, offset int) ([]domain.Transfer, error) {
	return []domain.Transfer{}, nil
}
func (m *MockInventoryRepo) GetVariantForCut(ctx context.Context, variantID uuid.UUID) (*domain.CutPiece, error) {
	return nil, nil
}
func (m *MockInventoryRepo) GetLatestIngressMovementLine(ctx context.Context, warehouseID, variantID uuid.UUID) (*uuid.UUID, error) {
	return nil, nil
}
func (m *MockInventoryRepo) ExecuteTransaction(ctx context.Context, fn func(txRepo usecases.InventoryTxRepository) error) error {
	if m.ExecuteTransactionFn != nil {
		return m.ExecuteTransactionFn(ctx, fn)
	}
	if m.TxRepo == nil {
		m.TxRepo = &MockInventoryTxRepo{}
	}
	return fn(m.TxRepo)
}

// =============================================================================
// Tests exhaustivos de ramas para ReversalUseCase
// =============================================================================

func TestRegisterReversalUseCase_BranchCoverage(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewRealClock()
	warehouseID := uuid.New()
	actorID := uuid.New()
	targetDocID := uuid.New()
	variantID := uuid.New()
	lineID := uuid.New()

	baseDoc := func() (*domain.MovementDocument, []domain.MovementLine) {
		doc := &domain.MovementDocument{
			ID:           targetDocID,
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			IsReversed:   false,
			UserID:       actorID,
			CreatedAt:    time.Now(),
		}
		lines := []domain.MovementLine{
			{ID: lineID, DocumentID: targetDocID, VariantID: variantID, WarehouseID: warehouseID, QuantityDelta: 10, Seq: 1},
		}
		return doc, lines
	}

	t.Run("Rechaza observacion vacia", func(t *testing.T) {
		repo := &MockInventoryRepo{}
		uc := usecases.NewRegisterReversalUseCase(repo, clk)

		_, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "   ",
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
			t.Fatalf("esperaba CodeInvalidInput por observacion vacia, obtuvo: %v", err)
		}
	})

	t.Run("Propaga error de GetDocumentWithLines", func(t *testing.T) {
		expectedErr := errors.New("db error")
		repo := &MockInventoryRepo{
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return nil, nil, expectedErr
			},
		}
		uc := usecases.NewRegisterReversalUseCase(repo, clk)

		_, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Observacion valida",
		})
		if !errors.Is(err, expectedErr) {
			t.Fatalf("esperaba error propagado de repo, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza documento ya revertido si no hay IdempotencyKey", func(t *testing.T) {
		doc, lines := baseDoc()
		doc.IsReversed = true
		repo := &MockInventoryRepo{
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
		}
		uc := usecases.NewRegisterReversalUseCase(repo, clk)

		_, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:        actorID,
			ActorRole:      "dueño",
			DocumentID:     targetDocID,
			Observations:   "Observacion valida",
			IdempotencyKey: "",
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeConflict {
			t.Fatalf("esperaba CodeConflict por documento ya revertido sin clave, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza revertir un documento de tipo reversion", func(t *testing.T) {
		doc, lines := baseDoc()
		doc.DocumentType = domain.MovementTypeReversion
		repo := &MockInventoryRepo{
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
		}
		uc := usecases.NewRegisterReversalUseCase(repo, clk)

		_, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Observacion valida",
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
			t.Fatalf("esperaba CodeInvalidInput por intentar revertir reversion, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza revertir un documento con ReversalOfID no nulo", func(t *testing.T) {
		doc, lines := baseDoc()
		parentID := uuid.New()
		doc.ReversalOfID = &parentID
		repo := &MockInventoryRepo{
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
		}
		uc := usecases.NewRegisterReversalUseCase(repo, clk)

		_, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Observacion valida",
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
			t.Fatalf("esperaba CodeInvalidInput por ReversalOfID no nulo, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza revertir transferencia o corte", func(t *testing.T) {
		types := []domain.MovementType{domain.MovementTypeTransferencia, domain.MovementTypeCorte}
		for _, mType := range types {
			doc, lines := baseDoc()
			doc.DocumentType = mType
			repo := &MockInventoryRepo{
				GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
					return doc, lines, nil
				},
			}
			uc := usecases.NewRegisterReversalUseCase(repo, clk)

			_, err := uc.Execute(ctx, usecases.RegisterReversalInput{
				ActorID:      actorID,
				ActorRole:    "dueño",
				DocumentID:   targetDocID,
				Observations: "Observacion valida",
			})
			var appErr *apperrors.DomainError
			if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
				t.Fatalf("esperaba CodeInvalidInput para tipo %s, obtuvo: %v", mType, err)
			}
		}
	})

	t.Run("Rechaza documento original sin lineas", func(t *testing.T) {
		doc, _ := baseDoc()
		repo := &MockInventoryRepo{
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, []domain.MovementLine{}, nil
			},
		}
		uc := usecases.NewRegisterReversalUseCase(repo, clk)

		_, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Observacion valida",
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
			t.Fatalf("esperaba CodeInvalidInput por documento sin lineas, obtuvo: %v", err)
		}
	})

	t.Run("Exito con hooks de stock minimo: cruce descendente y ascendente", func(t *testing.T) {
		doc, lines := baseDoc()
		var alertCreated, alertResolved bool

		txRepo := &MockInventoryTxRepo{
			GetMinStocksFn: func(ctx context.Context, wID uuid.UUID, vIDs []uuid.UUID) (map[uuid.UUID]int, error) {
				return map[uuid.UUID]int{variantID: 50}, nil
			},
			LockStockBalancesFn: func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
				// Saldo inicial 55, delta inverso es -10 -> saldo final 45 (cruce descendente < 50)
				b, _ := domain.NewStockBalance(variantID, warehouseID, 55, time.Now())
				return map[domain.StockKey]*domain.StockBalance{keys[0]: b}, nil
			},
			CreateAlertFn: func(ctx context.Context, alertType, dedupKey, severity string, payload []byte) error {
				alertCreated = true
				return nil
			},
			ResolveAlertFn: func(ctx context.Context, dedupKey string) error {
				alertResolved = true
				return nil
			},
		}

		repo := &MockInventoryRepo{
			TxRepo: txRepo,
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
		}
		uc := usecases.NewRegisterReversalUseCase(repo, clk)

		res, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Reversion legitima con motivo por defecto",
			ReasonCode:   "", // Debe aplicar anulacion_error
		})
		if err != nil {
			t.Fatalf("reversion con hook debio tener exito: %v", err)
		}
		if res.DocumentID == uuid.Nil {
			t.Fatal("debio retornar DocumentID no nulo")
		}
		if !alertCreated {
			t.Fatal("debio generar alerta por cruce descendente de stock minimo")
		}

		// Ahora probamos la rama de cruce ascendente (ej. revirtiendo una salida)
		// Saldo inicial 40, delta inverso es +15 -> saldo final 55 (cruce ascendente >= 50)
		lines[0].QuantityDelta = -15
		txRepo.LockStockBalancesFn = func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
			b, _ := domain.NewStockBalance(variantID, warehouseID, 40, time.Now())
			return map[domain.StockKey]*domain.StockBalance{keys[0]: b}, nil
		}

		_, err = uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Reversion de salida",
			ReasonCode:   "anulacion_error",
		})
		if err != nil {
			t.Fatalf("reversion ascendente debio tener exito: %v", err)
		}
		if !alertResolved {
			t.Fatal("debio resolver alerta por cruce ascendente de stock minimo")
		}
	})

	t.Run("Hook propaga errores de GetMinStocks, CreateAlert y ResolveAlert", func(t *testing.T) {
		doc, lines := baseDoc()

		// 1. Error en GetMinStocks
		errMin := errors.New("min stock error")
		txRepo1 := &MockInventoryTxRepo{
			GetMinStocksFn: func(ctx context.Context, wID uuid.UUID, vIDs []uuid.UUID) (map[uuid.UUID]int, error) {
				return nil, errMin
			},
		}
		repo1 := &MockInventoryRepo{
			TxRepo: txRepo1,
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
		}
		uc1 := usecases.NewRegisterReversalUseCase(repo1, clk)
		_, err := uc1.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Test hook error",
		})
		if !errors.Is(err, errMin) {
			t.Fatalf("esperaba error de GetMinStocks, obtuvo: %v", err)
		}

		// 2. Error en CreateAlert
		errAlert := errors.New("alert create error")
		txRepo2 := &MockInventoryTxRepo{
			GetMinStocksFn: func(ctx context.Context, wID uuid.UUID, vIDs []uuid.UUID) (map[uuid.UUID]int, error) {
				return map[uuid.UUID]int{variantID: 50}, nil
			},
			LockStockBalancesFn: func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
				b, _ := domain.NewStockBalance(variantID, warehouseID, 55, time.Now())
				return map[domain.StockKey]*domain.StockBalance{keys[0]: b}, nil
			},
			CreateAlertFn: func(ctx context.Context, alertType, dedupKey, severity string, payload []byte) error {
				return errAlert
			},
		}
		repo2 := &MockInventoryRepo{
			TxRepo: txRepo2,
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
		}
		uc2 := usecases.NewRegisterReversalUseCase(repo2, clk)
		_, err = uc2.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Test alert error",
		})
		if !errors.Is(err, errAlert) {
			t.Fatalf("esperaba error de CreateAlert, obtuvo: %v", err)
		}

		// 3. Error en ResolveAlert
		errResolve := errors.New("resolve error")
		lines[0].QuantityDelta = -15
		txRepo3 := &MockInventoryTxRepo{
			GetMinStocksFn: func(ctx context.Context, wID uuid.UUID, vIDs []uuid.UUID) (map[uuid.UUID]int, error) {
				return map[uuid.UUID]int{variantID: 50}, nil
			},
			LockStockBalancesFn: func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
				b, _ := domain.NewStockBalance(variantID, warehouseID, 40, time.Now())
				return map[domain.StockKey]*domain.StockBalance{keys[0]: b}, nil
			},
			ResolveAlertFn: func(ctx context.Context, dedupKey string) error {
				return errResolve
			},
		}
		repo3 := &MockInventoryRepo{
			TxRepo: txRepo3,
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
		}
		uc3 := usecases.NewRegisterReversalUseCase(repo3, clk)
		_, err = uc3.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Test resolve error",
		})
		if !errors.Is(err, errResolve) {
			t.Fatalf("esperaba error de ResolveAlert, obtuvo: %v", err)
		}
	})

	t.Run("Utiliza FixedClock inyectado para sellar CreatedAt en documento de anulacion", func(t *testing.T) {
		fixedTime := time.Date(2026, 11, 18, 14, 30, 0, 0, time.UTC)
		fixedClk := clock.NewFixedClock(fixedTime)
		doc, lines := baseDoc()
		var capturedDoc *domain.MovementDocument
		repo := &MockInventoryRepo{
			GetDocumentWithLinesFn: func(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
				return doc, lines, nil
			},
			TxRepo: &MockInventoryTxRepo{
				LockStockBalancesFn: func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
					b, _ := domain.NewStockBalance(variantID, warehouseID, 20, time.Now())
					return map[domain.StockKey]*domain.StockBalance{keys[0]: b}, nil
				},
				CreateMovementDocumentFn: func(ctx context.Context, d *domain.MovementDocument) error {
					capturedDoc = d
					return nil
				},
			},
		}

		uc := usecases.NewRegisterReversalUseCase(repo, fixedClk)
		res, err := uc.Execute(ctx, usecases.RegisterReversalInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			DocumentID:   targetDocID,
			Observations: "Anulacion con FixedClock",
		})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if capturedDoc == nil {
			t.Fatal("esperaba que CreateMovementDocument fuera llamado")
		}
		if !capturedDoc.CreatedAt.Equal(fixedTime) {
			t.Fatalf("esperaba CreatedAt %v en documento guardado, obtuvo %v", fixedTime, capturedDoc.CreatedAt)
		}
		if !res.CreatedAt.Equal(fixedTime) {
			t.Fatalf("esperaba res.CreatedAt %v, obtuvo %v", fixedTime, res.CreatedAt)
		}
	})
}

// =============================================================================
// Tests exhaustivos de ramas para OpeningUseCase
// =============================================================================

func TestImportOpeningUseCase_BranchCoverage(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewRealClock()
	warehouseID := uuid.New()
	actorID := uuid.New()
	variantID := uuid.New()

	t.Run("Rechaza apertura sin lineas", func(t *testing.T) {
		repo := &MockInventoryRepo{}
		uc := usecases.NewImportOpeningUseCase(repo, clk)

		_, err := uc.Execute(ctx, usecases.ImportOpeningInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			Lines:       []usecases.LineItemInput{},
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
			t.Fatalf("esperaba CodeInvalidInput por lineas vacias, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza apertura con cantidad <= 0", func(t *testing.T) {
		repo := &MockInventoryRepo{}
		uc := usecases.NewImportOpeningUseCase(repo, clk)

		for _, q := range []int{0, -5} {
			_, err := uc.Execute(ctx, usecases.ImportOpeningInput{
				ActorID:     actorID,
				ActorRole:   "dueño",
				WarehouseID: warehouseID,
				Lines: []usecases.LineItemInput{
					{VariantID: variantID, Quantity: q},
				},
			})
			var appErr *apperrors.DomainError
			if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
				t.Fatalf("esperaba CodeInvalidInput para cantidad %d, obtuvo: %v", q, err)
			}
		}
	})

	t.Run("Exito con motivo por defecto y resolucion de alerta de stock minimo", func(t *testing.T) {
		var alertResolved bool
		txRepo := &MockInventoryTxRepo{
			GetMinStocksFn: func(ctx context.Context, wID uuid.UUID, vIDs []uuid.UUID) (map[uuid.UUID]int, error) {
				return map[uuid.UUID]int{variantID: 50}, nil
			},
			LockStockBalancesFn: func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
				// Saldo inicial 0, cantidad 100 -> saldo final 100 (cruce ascendente >= 50)
				b, _ := domain.NewStockBalance(variantID, warehouseID, 0, time.Now())
				return map[domain.StockKey]*domain.StockBalance{keys[0]: b}, nil
			},
			ResolveAlertFn: func(ctx context.Context, dedupKey string) error {
				alertResolved = true
				return nil
			},
		}

		repo := &MockInventoryRepo{TxRepo: txRepo}
		uc := usecases.NewImportOpeningUseCase(repo, clk)

		res, err := uc.Execute(ctx, usecases.ImportOpeningInput{
			ActorID:      actorID,
			ActorRole:    "dueño",
			WarehouseID:  warehouseID,
			ReasonCode:   "", // Debe aplicar apertura_inventario
			Observations: "Apertura de inventario inicial",
			Lines: []usecases.LineItemInput{
				{VariantID: variantID, Quantity: 100},
			},
		})
		if err != nil {
			t.Fatalf("apertura debio tener exito: %v", err)
		}
		if res.DocumentID == uuid.Nil {
			t.Fatal("debio retornar DocumentID no nulo")
		}
		if !alertResolved {
			t.Fatal("debio resolver alerta de stock minimo al superar el umbral en apertura")
		}
	})

	t.Run("Hook propaga errores de GetMinStocks y ResolveAlert", func(t *testing.T) {
		// 1. Error en GetMinStocks
		errMin := errors.New("get min stock error")
		txRepo1 := &MockInventoryTxRepo{
			GetMinStocksFn: func(ctx context.Context, wID uuid.UUID, vIDs []uuid.UUID) (map[uuid.UUID]int, error) {
				return nil, errMin
			},
		}
		repo1 := &MockInventoryRepo{TxRepo: txRepo1}
		uc1 := usecases.NewImportOpeningUseCase(repo1, clk)

		_, err := uc1.Execute(ctx, usecases.ImportOpeningInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			Lines:       []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
		})
		if !errors.Is(err, errMin) {
			t.Fatalf("esperaba error de GetMinStocks, obtuvo: %v", err)
		}

		// 2. Error en ResolveAlert
		errResolve := errors.New("resolve alert error")
		txRepo2 := &MockInventoryTxRepo{
			GetMinStocksFn: func(ctx context.Context, wID uuid.UUID, vIDs []uuid.UUID) (map[uuid.UUID]int, error) {
				return map[uuid.UUID]int{variantID: 5}, nil
			},
			LockStockBalancesFn: func(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
				b, _ := domain.NewStockBalance(variantID, warehouseID, 0, time.Now())
				return map[domain.StockKey]*domain.StockBalance{keys[0]: b}, nil
			},
			ResolveAlertFn: func(ctx context.Context, dedupKey string) error {
				return errResolve
			},
		}
		repo2 := &MockInventoryRepo{TxRepo: txRepo2}
		uc2 := usecases.NewImportOpeningUseCase(repo2, clk)

		_, err = uc2.Execute(ctx, usecases.ImportOpeningInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			Lines:       []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
		})
		if !errors.Is(err, errResolve) {
			t.Fatalf("esperaba error de ResolveAlert, obtuvo: %v", err)
		}
	})
}

// =============================================================================
// Tests exhaustivos de ramas para GetKardexUseCase
// =============================================================================

func TestGetKardexUseCase_BranchCoverage(t *testing.T) {
	ctx := context.Background()
	warehouseID := uuid.New()
	variantID := uuid.New()
	actorID := uuid.New()

	t.Run("Rechaza warehouse_id vacio", func(t *testing.T) {
		repo := &MockInventoryRepo{}
		uc := usecases.NewGetKardexUseCase(repo)

		_, err := uc.Execute(ctx, usecases.GetKardexInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: uuid.Nil,
			VariantID:   variantID,
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
			t.Fatalf("esperaba CodeInvalidInput por warehouse_id vacio, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza variant_id vacio", func(t *testing.T) {
		repo := &MockInventoryRepo{}
		uc := usecases.NewGetKardexUseCase(repo)

		_, err := uc.Execute(ctx, usecases.GetKardexInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			VariantID:   uuid.Nil,
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
			t.Fatalf("esperaba CodeInvalidInput por variant_id vacio, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza rol no global fuera de alcance", func(t *testing.T) {
		repo := &MockInventoryRepo{}
		uc := usecases.NewGetKardexUseCase(repo)

		otherWarehouse := uuid.New()
		_, err := uc.Execute(ctx, usecases.GetKardexInput{
			ActorID:           actorID,
			ActorRole:         "encargado_almacen",
			ActorWarehouseIDs: []uuid.UUID{otherWarehouse},
			WarehouseID:       warehouseID,
			VariantID:         variantID,
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeWarehouseOutOfScope {
			t.Fatalf("esperaba CodeWarehouseOutOfScope para rol no asignado a la sede, obtuvo: %v", err)
		}
	})

	t.Run("Propaga error de IsWarehouseActive", func(t *testing.T) {
		expectedErr := errors.New("db error")
		repo := &MockInventoryRepo{
			IsWarehouseActiveFn: func(ctx context.Context, wID uuid.UUID) (bool, error) {
				return false, expectedErr
			},
		}
		uc := usecases.NewGetKardexUseCase(repo)

		_, err := uc.Execute(ctx, usecases.GetKardexInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			VariantID:   variantID,
		})
		if !errors.Is(err, expectedErr) {
			t.Fatalf("esperaba error propagado de IsWarehouseActive, obtuvo: %v", err)
		}
	})

	t.Run("Rechaza sede inactiva", func(t *testing.T) {
		repo := &MockInventoryRepo{
			IsWarehouseActiveFn: func(ctx context.Context, wID uuid.UUID) (bool, error) {
				return false, nil
			},
		}
		uc := usecases.NewGetKardexUseCase(repo)

		_, err := uc.Execute(ctx, usecases.GetKardexInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			VariantID:   variantID,
		})
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeWarehouseOutOfScope {
			t.Fatalf("esperaba CodeWarehouseOutOfScope para sede inactiva, obtuvo: %v", err)
		}
	})

	t.Run("Ajuste de limite por defecto (<= 0) y acotado (> 100)", func(t *testing.T) {
		var capturedLimit int
		repo := &MockInventoryRepo{
			IsWarehouseActiveFn: func(ctx context.Context, wID uuid.UUID) (bool, error) {
				return true, nil
			},
			GetKardexFn: func(ctx context.Context, filter domain.KardexFilter) ([]domain.KardexEntry, error) {
				capturedLimit = filter.Limit
				return []domain.KardexEntry{}, nil
			},
		}
		uc := usecases.NewGetKardexUseCase(repo)

		// 1. Limite <= 0 -> default 50
		_, err := uc.Execute(ctx, usecases.GetKardexInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			VariantID:   variantID,
			Limit:       0,
		})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if capturedLimit != 50 {
			t.Errorf("limite por defecto esperado 50, obtenido %d", capturedLimit)
		}

		// 2. Limite > 100 -> tope 100
		_, err = uc.Execute(ctx, usecases.GetKardexInput{
			ActorID:     actorID,
			ActorRole:   "dueño",
			WarehouseID: warehouseID,
			VariantID:   variantID,
			Limit:       250,
		})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if capturedLimit != 100 {
			t.Errorf("limite acotado esperado 100, obtenido %d", capturedLimit)
		}
	})
}
