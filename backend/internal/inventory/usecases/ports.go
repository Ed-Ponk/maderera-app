package usecases

import (
	"context"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/inventory/domain"
)

type IdempotencyRecord struct {
	ResponseStatus int
	ResponseBody   []byte
	RequestHash    string
}

type ReconciliationDiscrepancy struct {
	VariantID       uuid.UUID `json:"variant_id"`
	WarehouseID     uuid.UUID `json:"warehouse_id"`
	CurrentStock    int       `json:"current_stock"`
	CalculatedStock int       `json:"calculated_stock"`
	Difference      int       `json:"difference"`
}

type ReconciliationReport struct {
	TotalDiscrepancies int
	AlertsEmitted      int
	Discrepancies      []ReconciliationDiscrepancy
}

// InventoryRepository define el puerto secundario (salida) de persistencia para el módulo de inventario.
// Cumple con la arquitectura hexagonal: los casos de uso dependen exclusivamente de esta abstracción.
type InventoryRepository interface {
	// Verificaciones previas a la transacción (sin locks)
	IsWarehouseActive(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	GetWarehouseAllowNegative(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	GetReasonByCode(ctx context.Context, code string) (*domain.MovementReason, error)
	GetReasonByID(ctx context.Context, id uuid.UUID) (*domain.MovementReason, error)
	GetStockByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]domain.StockBalance, error)
	GetStockForWarehouses(ctx context.Context, warehouseIDs []uuid.UUID) ([]domain.StockBalance, error)
	GetDocumentWithLines(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error)
	GetKardex(ctx context.Context, filter domain.KardexFilter) ([]domain.KardexEntry, error)
	ListAdjustments(ctx context.Context, warehouseIDs []uuid.UUID, limit, offset int) ([]domain.AdjustmentSummary, error)

	// Conciliación de inventario (REPEATABLE READ READ ONLY)
	ExecuteReconciliation(ctx context.Context) ([]ReconciliationDiscrepancy, error)
	CreateReconciliationAlert(ctx context.Context, warehouseID uuid.UUID, dedupKey string, payload []byte) error

	// Costos pendientes y regularización (Entrega 4B)
	GetPendingCosts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, cursorSeq int64, limit int) ([]domain.PendingCostItem, *int64, error)
	GetOpeningPendingCosts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, cursorSeq int64, limit int) ([]domain.PendingCostItem, *int64, error)
	HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error)
	GetUnregularizedStock(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID) ([]domain.UnregularizedStockItem, error)
	GetMovementLineForCosting(ctx context.Context, lineID uuid.UUID) (*domain.MovementLineForCosting, error)

	// Transferencias y Cortes (Fase 5A)
	GetTransferByID(ctx context.Context, id uuid.UUID) (*domain.Transfer, error)
	ListTransfers(ctx context.Context, warehouseID *uuid.UUID, status *domain.TransferStatus, limit, offset int) ([]domain.Transfer, error)
	GetVariantForCut(ctx context.Context, variantID uuid.UUID) (*domain.CutPiece, error)

	// Ejecución atómica transaccional
	ExecuteTransaction(ctx context.Context, fn func(txRepo InventoryTxRepository) error) error
}

// InventoryTxRepository expone las operaciones transaccionales para ejecutar movimientos atómicos.
type InventoryTxRepository interface {
	// Idempotencia dentro de la transacción de negocio (sin advisory locks globales)
	// Retorna isNew = true cuando la fila fue recién insertada (xmax = 0 en PostgreSQL).
	ReserveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key, requestHash string) (rec *IdempotencyRecord, isNew bool, err error)
	SaveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key string, status int, body []byte) error

	// Configuración de sede transaccional
	GetWarehouseAllowNegative(ctx context.Context, warehouseID uuid.UUID) (bool, error)

	// Protocolo de bloqueo en orden canónico determinista anti-deadlock
	EnsureStockBalanceRows(ctx context.Context, keys []domain.StockKey) error
	LockStockBalances(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error)
	UpdateStockBalanceByDelta(ctx context.Context, variantID, warehouseID uuid.UUID, delta int, updatedAt time.Time) error

	// Stock mínimo y apertura
	GetMinStocks(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (map[uuid.UUID]int, error)
	HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error)

	// Persistencia inmutable de movimientos
	CreateMovementDocument(ctx context.Context, doc *domain.MovementDocument) error
	CreateMovementLines(ctx context.Context, lines []domain.MovementLine) error

	// Costos de líneas (Entrega 4B)
	CreateMovementLineCosts(ctx context.Context, costs []domain.MovementLineCost) error
	CreateMovementLineCost(ctx context.Context, cost *domain.MovementLineCost) error
	GetMovementLineForCosting(ctx context.Context, lineID uuid.UUID) (*domain.MovementLineForCosting, error)

	// Transferencias y Cortes (Fase 5A)
	CreateTransfer(ctx context.Context, t *domain.Transfer) error
	GetTransferForUpdate(ctx context.Context, id uuid.UUID) (*domain.Transfer, error)
	UpdateTransferStatus(ctx context.Context, id uuid.UUID, status domain.TransferStatus, docID *uuid.UUID, userID uuid.UUID, timestamp time.Time) error
	UpdateTransferLinesReceived(ctx context.Context, transferID uuid.UUID, lines []domain.TransferLine) error
	GetLatestIngressMovementLine(ctx context.Context, warehouseID, variantID uuid.UUID) (*uuid.UUID, error)

	// Alertas y Outbox
	CreateOutboxEvent(ctx context.Context, eventType, dedupKey string, payload []byte) error
	CreateAlert(ctx context.Context, alertType, dedupKey, severity string, payload []byte) error
	ResolveAlert(ctx context.Context, dedupKey string) error

	// Auditoría
	CreateAuditLog(ctx context.Context, entry *auditDomain.AuditEntry) error
}
