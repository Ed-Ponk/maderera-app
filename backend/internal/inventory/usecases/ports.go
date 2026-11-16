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

// InventoryRepository define el puerto secundario (salida) de persistencia para el módulo de inventario.
// Cumple con la arquitectura hexagonal: los casos de uso dependen exclusivamente de esta abstracción.
type InventoryRepository interface {
	// Verificaciones previas a la transacción (sin locks)
	IsWarehouseActive(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	GetWarehouseAllowNegative(ctx context.Context, warehouseID uuid.UUID) (bool, error)
	GetReasonByCode(ctx context.Context, code string) (*domain.MovementReason, error)
	GetReasonByID(ctx context.Context, id uuid.UUID) (*domain.MovementReason, error)
	GetStockByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]domain.StockBalance, error)

	// Ejecución atómica transaccional
	ExecuteTransaction(ctx context.Context, fn func(txRepo InventoryTxRepository) error) error
}

// InventoryTxRepository expone las operaciones transaccionales para ejecutar movimientos atómicos.
type InventoryTxRepository interface {
	// Idempotencia dentro de la transacción de negocio (sin advisory locks globales)
	ReserveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key, requestHash string) (*IdempotencyRecord, error)
	SaveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key string, status int, body []byte) error

	// Protocolo de bloqueo en orden canónico determinista anti-deadlock
	EnsureStockBalanceRows(ctx context.Context, keys []domain.StockKey) error
	LockStockBalances(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error)
	UpdateStockBalance(ctx context.Context, variantID, warehouseID uuid.UUID, newStock int, updatedAt time.Time) error

	// Stock mínimo
	GetMinStocks(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (map[uuid.UUID]int, error)

	// Persistencia inmutable de movimientos
	CreateMovementDocument(ctx context.Context, doc *domain.MovementDocument) error
	CreateMovementLines(ctx context.Context, lines []domain.MovementLine) error

	// Alertas y Outbox
	CreateOutboxEvent(ctx context.Context, eventType, dedupKey string, payload []byte) error
	CreateAlert(ctx context.Context, alertType, dedupKey, severity string, payload []byte) error
	ResolveAlert(ctx context.Context, dedupKey string) error

	// Auditoría
	CreateAuditLog(ctx context.Context, entry *auditDomain.AuditEntry) error
}
