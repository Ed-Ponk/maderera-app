package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/internal/inventory/usecases"
)

type pgxInventoryRepository struct {
	pool *pgxpool.Pool
}

func NewPGXInventoryRepository(pool *pgxpool.Pool) usecases.InventoryRepository {
	return &pgxInventoryRepository{pool: pool}
}

func (r *pgxInventoryRepository) IsWarehouseActive(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	var active bool
	err := r.pool.QueryRow(ctx, `
		SELECT is_active FROM warehouses WHERE id = $1
	`, warehouseID).Scan(&active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return active, nil
}

func (r *pgxInventoryRepository) GetWarehouseAllowNegative(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	var allowNegative bool
	err := r.pool.QueryRow(ctx, `
		SELECT allow_negative_stock FROM warehouses WHERE id = $1
	`, warehouseID).Scan(&allowNegative)
	if err != nil {
		return false, err
	}
	return allowNegative, nil
}

func (r *pgxInventoryRepository) GetReasonByCode(ctx context.Context, code string) (*domain.MovementReason, error) {
	var reason domain.MovementReason
	var appliesTo string
	err := r.pool.QueryRow(ctx, `
		SELECT id, code, name, applies_to, requires_observation, requires_reference, is_active, created_at
		FROM movement_reasons
		WHERE code = $1
	`, code).Scan(
		&reason.ID,
		&reason.Code,
		&reason.Name,
		&appliesTo,
		&reason.RequiresObservation,
		&reason.RequiresReference,
		&reason.IsActive,
		&reason.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	reason.AppliesTo = domain.MovementType(appliesTo)
	return &reason, nil
}

func (r *pgxInventoryRepository) GetReasonByID(ctx context.Context, id uuid.UUID) (*domain.MovementReason, error) {
	var reason domain.MovementReason
	var appliesTo string
	err := r.pool.QueryRow(ctx, `
		SELECT id, code, name, applies_to, requires_observation, requires_reference, is_active, created_at
		FROM movement_reasons
		WHERE id = $1
	`, id).Scan(
		&reason.ID,
		&reason.Code,
		&reason.Name,
		&appliesTo,
		&reason.RequiresObservation,
		&reason.RequiresReference,
		&reason.IsActive,
		&reason.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	reason.AppliesTo = domain.MovementType(appliesTo)
	return &reason, nil
}

func (r *pgxInventoryRepository) ExecuteTransaction(ctx context.Context, fn func(txRepo usecases.InventoryTxRepository) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Límite de espera de lock a nivel de transacción
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
		return err
	}

	txRepo := &pgxInventoryTxRepository{tx: tx}
	if err := fn(txRepo); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

type pgxInventoryTxRepository struct {
	tx pgx.Tx
}

func (t *pgxInventoryTxRepository) AcquireIdempotencyLock(ctx context.Context, lockKey string) error {
	_, err := t.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey)
	return err
}

func (t *pgxInventoryTxRepository) GetIdempotencyRecord(ctx context.Context, userID uuid.UUID, endpoint, key string) (*usecases.IdempotencyRecord, error) {
	var rec usecases.IdempotencyRecord
	err := t.tx.QueryRow(ctx, `
		SELECT response_status, response_body, request_hash
		FROM idempotency_keys
		WHERE user_id = $1 AND endpoint = $2 AND key = $3
	`, userID, endpoint, key).Scan(&rec.ResponseStatus, &rec.ResponseBody, &rec.RequestHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (t *pgxInventoryTxRepository) SaveIdempotencyRecord(ctx context.Context, userID uuid.UUID, endpoint, key, requestHash string, status int, body []byte) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO idempotency_keys (user_id, endpoint, key, request_hash, response_status, response_body, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, now() + interval '24 hours')
		ON CONFLICT (user_id, endpoint, key)
		DO UPDATE SET response_status = EXCLUDED.response_status, response_body = EXCLUDED.response_body
	`, userID, endpoint, key, requestHash, status, body)
	return err
}

func (t *pgxInventoryTxRepository) EnsureStockBalanceRows(ctx context.Context, keys []domain.StockKey) error {
	for _, k := range keys {
		_, err := t.tx.Exec(ctx, `
			INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
			VALUES ($1, $2, 0, now())
			ON CONFLICT (variant_id, warehouse_id) DO NOTHING
		`, k.VariantID, k.WarehouseID)
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *pgxInventoryTxRepository) LockStockBalances(ctx context.Context, keys []domain.StockKey) (map[domain.StockKey]*domain.StockBalance, error) {
	balances := make(map[domain.StockKey]*domain.StockBalance, len(keys))
	for _, k := range keys {
		var currentStock int
		var updatedAt time.Time
		err := t.tx.QueryRow(ctx, `
			SELECT current_stock, updated_at
			FROM stock_balances
			WHERE variant_id = $1 AND warehouse_id = $2
			FOR UPDATE
		`, k.VariantID, k.WarehouseID).Scan(&currentStock, &updatedAt)
		if err != nil {
			return nil, err
		}
		bal, err := domain.NewStockBalance(k.VariantID, k.WarehouseID, currentStock, updatedAt)
		if err != nil {
			return nil, err
		}
		balances[k] = bal
	}
	return balances, nil
}

func (t *pgxInventoryTxRepository) UpdateStockBalance(ctx context.Context, variantID, warehouseID uuid.UUID, newStock int, updatedAt time.Time) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE stock_balances
		SET current_stock = $1, updated_at = $2
		WHERE variant_id = $3 AND warehouse_id = $4
	`, newStock, updatedAt, variantID, warehouseID)
	return err
}

func (t *pgxInventoryTxRepository) CreateMovementDocument(ctx context.Context, doc *domain.MovementDocument) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO movement_documents (
			id, warehouse_id, document_type, reason_id, entry_date,
			supplier, reference_text, observations, reversal_of_id, user_id, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`,
		doc.ID,
		doc.WarehouseID,
		string(doc.DocumentType),
		doc.ReasonID,
		doc.EntryDate,
		doc.Supplier,
		doc.ReferenceText,
		doc.Observations,
		doc.ReversalOfID,
		doc.UserID,
		doc.CreatedAt,
	)
	return err
}

func (t *pgxInventoryTxRepository) CreateMovementLines(ctx context.Context, lines []domain.MovementLine) error {
	for _, l := range lines {
		_, err := t.tx.Exec(ctx, `
			INSERT INTO movement_lines (
				id, document_id, variant_id, warehouse_id, quantity_delta,
				is_unstocked_exit, reverses_line_id, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`,
			l.ID,
			l.DocumentID,
			l.VariantID,
			l.WarehouseID,
			l.QuantityDelta,
			l.IsUnstockedExit,
			l.ReversesLineID,
			l.CreatedAt,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *pgxInventoryTxRepository) CreateOutboxEvent(ctx context.Context, eventType, dedupKey string, payload []byte) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO outbox_events (event_type, dedup_key, payload, status)
		VALUES ($1, $2, $3, 'pending')
		ON CONFLICT (dedup_key) WHERE status = 'pending' AND dedup_key IS NOT NULL DO NOTHING
	`, eventType, dedupKey, payload)
	return err
}

func (t *pgxInventoryTxRepository) CreateAlert(ctx context.Context, alertType, dedupKey, severity string, payload []byte) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO alerts (alert_type, dedup_key, severity, payload)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (dedup_key) WHERE resolved_at IS NULL AND dedup_key IS NOT NULL DO NOTHING
	`, alertType, dedupKey, severity, payload)
	return err
}

func (t *pgxInventoryTxRepository) CreateAuditLog(ctx context.Context, entry *auditDomain.AuditEntry) error {
	var oldDataJSON, newDataJSON []byte
	if entry.OldData != nil {
		oldDataJSON, _ = json.Marshal(entry.OldData)
	}
	if entry.NewData != nil {
		newDataJSON, _ = json.Marshal(entry.NewData)
	}

	_, err := t.tx.Exec(ctx, `
		INSERT INTO audit_log (
			id, action, actor_id, actor_role, ip_address, user_agent,
			entity_type, entity_id, warehouse_id, old_data, new_data, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`,
		entry.ID,
		entry.Action,
		entry.ActorID,
		entry.ActorRole,
		entry.IPAddress,
		entry.UserAgent,
		entry.EntityType,
		entry.EntityID,
		entry.WarehouseID,
		oldDataJSON,
		newDataJSON,
		entry.CreatedAt,
	)
	return err
}
