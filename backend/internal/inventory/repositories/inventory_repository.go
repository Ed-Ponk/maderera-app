package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/internal/inventory/usecases"
	apperrors "maderera/backend/platform/errors"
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

func (r *pgxInventoryRepository) GetStockByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]domain.StockBalance, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT variant_id, warehouse_id, current_stock, updated_at
		FROM stock_balances
		WHERE warehouse_id = $1
		ORDER BY variant_id ASC
	`, warehouseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var balances []domain.StockBalance
	for rows.Next() {
		var b domain.StockBalance
		if err := rows.Scan(&b.VariantID, &b.WarehouseID, &b.CurrentStock, &b.UpdatedAt); err != nil {
			return nil, err
		}
		balances = append(balances, b)
	}
	return balances, rows.Err()
}

func (r *pgxInventoryRepository) GetStockForWarehouses(ctx context.Context, warehouseIDs []uuid.UUID) ([]domain.StockBalance, error) {
	var rows pgx.Rows
	var err error
	if len(warehouseIDs) == 0 {
		rows, err = r.pool.Query(ctx, `
			SELECT sb.variant_id, sb.warehouse_id, sb.current_stock, sb.updated_at
			FROM stock_balances sb
			JOIN warehouses w ON sb.warehouse_id = w.id
			WHERE w.is_active = true
			ORDER BY sb.variant_id ASC, sb.warehouse_id ASC
		`)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT sb.variant_id, sb.warehouse_id, sb.current_stock, sb.updated_at
			FROM stock_balances sb
			JOIN warehouses w ON sb.warehouse_id = w.id
			WHERE w.is_active = true AND sb.warehouse_id = ANY($1)
			ORDER BY sb.variant_id ASC, sb.warehouse_id ASC
		`, warehouseIDs)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var balances []domain.StockBalance
	for rows.Next() {
		var b domain.StockBalance
		if err := rows.Scan(&b.VariantID, &b.WarehouseID, &b.CurrentStock, &b.UpdatedAt); err != nil {
			return nil, err
		}
		balances = append(balances, b)
	}
	return balances, rows.Err()
}

func (r *pgxInventoryRepository) GetDocumentWithLines(ctx context.Context, docID uuid.UUID) (*domain.MovementDocument, []domain.MovementLine, error) {
	var doc domain.MovementDocument
	var docType string
	var reasonID *uuid.UUID
	var entryDate *time.Time
	var reversalOfID *uuid.UUID

	err := r.pool.QueryRow(ctx, `
		SELECT md.id, md.warehouse_id, md.document_type, md.reason_id, md.entry_date, COALESCE(md.supplier, ''),
		       COALESCE(md.reference_text, ''), COALESCE(md.observations, ''), md.reversal_of_id, md.user_id, md.created_at,
		       EXISTS (SELECT 1 FROM movement_documents rev WHERE rev.reversal_of_id = md.id) AS is_reversed
		FROM movement_documents md
		WHERE md.id = $1
	`, docID).Scan(
		&doc.ID,
		&doc.WarehouseID,
		&docType,
		&reasonID,
		&entryDate,
		&doc.Supplier,
		&doc.ReferenceText,
		&doc.Observations,
		&reversalOfID,
		&doc.UserID,
		&doc.CreatedAt,
		&doc.IsReversed,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, apperrors.New(apperrors.CodeNotFound)
		}
		return nil, nil, err
	}
	doc.DocumentType = domain.MovementType(docType)
	doc.ReasonID = reasonID
	doc.EntryDate = entryDate
	doc.ReversalOfID = reversalOfID

	rows, err := r.pool.Query(ctx, `
		SELECT id, document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id, is_unstocked_exit, created_at
		FROM movement_lines
		WHERE document_id = $1
		ORDER BY seq ASC
	`, docID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var lines []domain.MovementLine
	for rows.Next() {
		var l domain.MovementLine
		if err := rows.Scan(
			&l.ID,
			&l.DocumentID,
			&l.VariantID,
			&l.WarehouseID,
			&l.QuantityDelta,
			&l.ReversesLineID,
			&l.IsUnstockedExit,
			&l.CreatedAt,
		); err != nil {
			return nil, nil, err
		}
		lines = append(lines, l)
	}
	return &doc, lines, rows.Err()
}

func (r *pgxInventoryRepository) GetKardex(ctx context.Context, filter domain.KardexFilter) ([]domain.KardexEntry, error) {
	query := `
		SELECT 
			ml.seq,
			ml.document_id,
			md.document_type,
			COALESCE(mr.applies_to, md.document_type) AS movement_type,
			COALESCE(mr.code, '') AS reason_code,
			ml.quantity_delta,
			SUM(ml.quantity_delta) OVER (PARTITION BY ml.warehouse_id, ml.variant_id ORDER BY ml.seq ASC)::int AS resulting_stock,
			COALESCE(md.reference_text, '') AS reference_text,
			COALESCE(md.observations, '') AS observations,
			ml.created_at
		FROM movement_lines ml
		JOIN movement_documents md ON md.id = ml.document_id
		LEFT JOIN movement_reasons mr ON mr.id = md.reason_id
		WHERE ml.warehouse_id = $1 AND ml.variant_id = $2
	`
	args := []any{filter.WarehouseID, filter.VariantID}
	argIdx := 3

	if filter.StartDate != nil {
		query += fmt.Sprintf(" AND ml.created_at >= $%d", argIdx)
		args = append(args, *filter.StartDate)
		argIdx++
	}
	if filter.EndDate != nil {
		query += fmt.Sprintf(" AND ml.created_at <= $%d", argIdx)
		args = append(args, *filter.EndDate)
		argIdx++
	}
	if filter.AfterSeq != nil && *filter.AfterSeq > 0 {
		query += fmt.Sprintf(" AND ml.seq > $%d", argIdx)
		args = append(args, *filter.AfterSeq)
		argIdx++
	}

	query += " ORDER BY ml.seq ASC"

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, filter.Limit)
		argIdx++
	}
	if filter.Offset > 0 {
		query += fmt.Sprintf(" OFFSET $%d", argIdx)
		args = append(args, filter.Offset)
		argIdx++
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []domain.KardexEntry
	for rows.Next() {
		var e domain.KardexEntry
		if err := rows.Scan(
			&e.Seq,
			&e.DocumentID,
			&e.DocumentType,
			&e.MovementType,
			&e.ReasonCode,
			&e.QuantityDelta,
			&e.ResultingStock,
			&e.ReferenceText,
			&e.Observations,
			&e.CreatedAt,
		); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (r *pgxInventoryRepository) ListAdjustments(ctx context.Context, warehouseIDs []uuid.UUID, limit, offset int) ([]domain.AdjustmentSummary, error) {
	if warehouseIDs != nil && len(warehouseIDs) == 0 {
		return []domain.AdjustmentSummary{}, nil
	}

	query := `
		SELECT 
			md.id,
			md.warehouse_id,
			md.user_id,
			COALESCE(mr.code, '') AS reason_code,
			COALESCE(mr.name, '') AS reason_name,
			COALESCE(md.observations, '') AS observations,
			md.created_at
		FROM movement_documents md
		LEFT JOIN movement_reasons mr ON mr.id = md.reason_id
		WHERE md.document_type = 'ajuste'
	`
	args := []any{}
	argIdx := 1
	if warehouseIDs != nil {
		query += fmt.Sprintf(" AND md.warehouse_id = ANY($%d)", argIdx)
		args = append(args, warehouseIDs)
		argIdx++
	}

	query += " ORDER BY md.created_at DESC"

	if limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, limit)
		argIdx++
	} else {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, 100)
		argIdx++
	}

	if offset > 0 {
		query += fmt.Sprintf(" OFFSET $%d", argIdx)
		args = append(args, offset)
		argIdx++
	}

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var adjustments []domain.AdjustmentSummary
	var docIDs []uuid.UUID
	docMap := make(map[uuid.UUID]int)

	for rows.Next() {
		var a domain.AdjustmentSummary
		if err := rows.Scan(
			&a.DocumentID,
			&a.WarehouseID,
			&a.CreatedBy,
			&a.ReasonCode,
			&a.ReasonName,
			&a.Observations,
			&a.CreatedAt,
		); err != nil {
			return nil, err
		}
		a.Lines = []domain.AdjustmentLineSummary{}
		docMap[a.DocumentID] = len(adjustments)
		adjustments = append(adjustments, a)
		docIDs = append(docIDs, a.DocumentID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(docIDs) == 0 {
		return []domain.AdjustmentSummary{}, nil
	}

	lineRows, err := r.pool.Query(ctx, `
		SELECT 
			ml.id,
			ml.document_id,
			ml.variant_id,
			ml.quantity_delta,
			ml.seq
		FROM movement_lines ml
		WHERE ml.document_id = ANY($1)
		ORDER BY ml.seq ASC
	`, docIDs)
	if err != nil {
		return nil, err
	}
	defer lineRows.Close()

	for lineRows.Next() {
		var docID uuid.UUID
		var line domain.AdjustmentLineSummary
		if err := lineRows.Scan(
			&line.ID,
			&docID,
			&line.VariantID,
			&line.QuantityDelta,
			&line.Seq,
		); err != nil {
			return nil, err
		}
		if idx, ok := docMap[docID]; ok {
			adjustments[idx].Lines = append(adjustments[idx].Lines, line)
		}
	}

	return adjustments, lineRows.Err()
}

func (r *pgxInventoryRepository) GetPendingCosts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, cursorSeq int64, limit int) ([]domain.PendingCostItem, *int64, error) {
	query := `
		SELECT ml.seq, ml.id AS line_id, ml.variant_id, ml.warehouse_id, 
		       ml.quantity_delta, ml.created_at,
		       md.id AS document_id, COALESCE(md.reference_text, '') AS reference_text, 
		       COALESCE(md.supplier, '') AS supplier, md.user_id AS created_by_user_id,
		       p.name AS product_name, v.canonical_key
		FROM movement_lines ml
		JOIN movement_documents md ON md.id = ml.document_id
		JOIN variants v ON v.id = ml.variant_id
		JOIN products p ON p.id = v.product_id
		LEFT JOIN movement_line_costs mlc ON mlc.line_id = ml.id
		WHERE md.document_type = 'ingreso'
		  AND NOT EXISTS (SELECT 1 FROM movement_documents rev WHERE rev.reversal_of_id = md.id)
		  AND mlc.line_id IS NULL
	`
	args := []any{}
	argIdx := 1

	if warehouseID != nil {
		query += fmt.Sprintf(" AND ml.warehouse_id = $%d", argIdx)
		args = append(args, *warehouseID)
		argIdx++
	} else if len(allowedWarehouseIDs) > 0 {
		query += fmt.Sprintf(" AND ml.warehouse_id = ANY($%d)", argIdx)
		args = append(args, allowedWarehouseIDs)
		argIdx++
	}

	if cursorSeq > 0 {
		query += fmt.Sprintf(" AND ml.seq > $%d", argIdx)
		args = append(args, cursorSeq)
		argIdx++
	}

	query += fmt.Sprintf(" ORDER BY ml.seq ASC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var items []domain.PendingCostItem
	for rows.Next() {
		var item domain.PendingCostItem
		err := rows.Scan(
			&item.Seq,
			&item.LineID,
			&item.VariantID,
			&item.WarehouseID,
			&item.QuantityDelta,
			&item.CreatedAt,
			&item.DocumentID,
			&item.ReferenceText,
			&item.Supplier,
			&item.CreatedByUserID,
			&item.ProductName,
			&item.CanonicalKey,
		)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	var nextCursor *int64
	if len(items) == limit && len(items) > 0 {
		lastSeq := items[len(items)-1].Seq
		nextCursor = &lastSeq
	}

	return items, nextCursor, nil
}

func (r *pgxInventoryRepository) GetOpeningPendingCosts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, cursorSeq int64, limit int) ([]domain.PendingCostItem, *int64, error) {
	query := `
		SELECT ml.seq, ml.id AS line_id, ml.variant_id, ml.warehouse_id, 
		       ml.quantity_delta, ml.created_at,
		       md.id AS document_id, COALESCE(md.reference_text, '') AS reference_text, 
		       COALESCE(md.supplier, '') AS supplier, md.user_id AS created_by_user_id,
		       p.name AS product_name, v.canonical_key
		FROM movement_lines ml
		JOIN movement_documents md ON md.id = ml.document_id
		JOIN variants v ON v.id = ml.variant_id
		JOIN products p ON p.id = v.product_id
		LEFT JOIN movement_line_costs mlc ON mlc.line_id = ml.id
		WHERE md.document_type = 'apertura'
		  AND NOT EXISTS (SELECT 1 FROM movement_documents rev WHERE rev.reversal_of_id = md.id)
		  AND mlc.line_id IS NULL
	`
	args := []any{}
	argIdx := 1

	if warehouseID != nil {
		query += fmt.Sprintf(" AND ml.warehouse_id = $%d", argIdx)
		args = append(args, *warehouseID)
		argIdx++
	} else if len(allowedWarehouseIDs) > 0 {
		query += fmt.Sprintf(" AND ml.warehouse_id = ANY($%d)", argIdx)
		args = append(args, allowedWarehouseIDs)
		argIdx++
	}

	if cursorSeq > 0 {
		query += fmt.Sprintf(" AND ml.seq > $%d", argIdx)
		args = append(args, cursorSeq)
		argIdx++
	}

	query += fmt.Sprintf(" ORDER BY ml.seq ASC LIMIT $%d", argIdx)
	args = append(args, limit)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var items []domain.PendingCostItem
	for rows.Next() {
		var item domain.PendingCostItem
		err := rows.Scan(
			&item.Seq,
			&item.LineID,
			&item.VariantID,
			&item.WarehouseID,
			&item.QuantityDelta,
			&item.CreatedAt,
			&item.DocumentID,
			&item.ReferenceText,
			&item.Supplier,
			&item.CreatedByUserID,
			&item.ProductName,
			&item.CanonicalKey,
		)
		if err != nil {
			return nil, nil, err
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	var nextCursor *int64
	if len(items) == limit && len(items) > 0 {
		lastSeq := items[len(items)-1].Seq
		nextCursor = &lastSeq
	}

	return items, nextCursor, nil
}

func (r *pgxInventoryRepository) HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error) {
	if len(variantIDs) == 0 {
		return false, nil
	}
	var count int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM movement_documents md
		JOIN movement_lines ml ON ml.document_id = md.id
		WHERE md.warehouse_id = $1 AND md.document_type = 'apertura' AND ml.variant_id = ANY($2)
	`, warehouseID, variantIDs).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *pgxInventoryRepository) GetUnregularizedStock(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID) ([]domain.UnregularizedStockItem, error) {
	query := `
		SELECT sb.warehouse_id, w.name AS warehouse_name, sb.variant_id,
		       p.name AS product_name, v.canonical_key, sb.current_stock,
		       last_exit.created_at AS last_exit_date,
		       last_exit.observations AS last_observations
		FROM stock_balances sb
		JOIN warehouses w ON w.id = sb.warehouse_id
		JOIN variants v ON v.id = sb.variant_id
		JOIN products p ON p.id = v.product_id
		LEFT JOIN LATERAL (
		    SELECT md.created_at, md.observations
		    FROM movement_lines ml
		    JOIN movement_documents md ON md.id = ml.document_id
		    WHERE ml.warehouse_id = sb.warehouse_id
		      AND ml.variant_id = sb.variant_id
		      AND ml.is_unstocked_exit = true
		    ORDER BY ml.seq DESC
		    LIMIT 1
		) last_exit ON true
		WHERE sb.current_stock < 0
		  AND w.allow_negative_stock = true
	`
	args := []any{}
	argIdx := 1

	if warehouseID != nil {
		query += fmt.Sprintf(" AND sb.warehouse_id = $%d", argIdx)
		args = append(args, *warehouseID)
		argIdx++
	} else if len(allowedWarehouseIDs) > 0 {
		query += fmt.Sprintf(" AND sb.warehouse_id = ANY($%d)", argIdx)
		args = append(args, allowedWarehouseIDs)
		argIdx++
	}

	query += " ORDER BY sb.warehouse_id, p.name, v.canonical_key"

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []domain.UnregularizedStockItem
	for rows.Next() {
		var item domain.UnregularizedStockItem
		err := rows.Scan(
			&item.WarehouseID,
			&item.WarehouseName,
			&item.VariantID,
			&item.ProductName,
			&item.CanonicalKey,
			&item.CurrentStock,
			&item.LastExitDate,
			&item.LastObservations,
		)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, rows.Err()
}

func (r *pgxInventoryRepository) GetMovementLineForCosting(ctx context.Context, lineID uuid.UUID) (*domain.MovementLineForCosting, error) {
	var info domain.MovementLineForCosting
	err := r.pool.QueryRow(ctx, `
		SELECT ml.id, ml.document_id, ml.warehouse_id, md.document_type,
		       EXISTS (SELECT 1 FROM movement_documents rev WHERE rev.reversal_of_id = md.id) AS is_reversed,
		       (mlc.id IS NOT NULL) AS has_cost
		FROM movement_lines ml
		JOIN movement_documents md ON md.id = ml.document_id
		LEFT JOIN movement_line_costs mlc ON mlc.line_id = ml.id
		WHERE ml.id = $1
	`, lineID).Scan(
		&info.LineID,
		&info.DocumentID,
		&info.WarehouseID,
		&info.DocumentType,
		&info.IsReversed,
		&info.HasCost,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeNotFound)
		}
		return nil, err
	}
	return &info, nil
}

func (r *pgxInventoryRepository) ExecuteReconciliation(ctx context.Context) ([]usecases.ReconciliationDiscrepancy, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT
			sb.variant_id,
			sb.warehouse_id,
			sb.current_stock,
			COALESCE(SUM(ml.quantity_delta), 0)::int AS calculated_stock,
			(sb.current_stock - COALESCE(SUM(ml.quantity_delta), 0))::int AS difference
		FROM stock_balances sb
		LEFT JOIN movement_lines ml 
		       ON sb.variant_id = ml.variant_id AND sb.warehouse_id = ml.warehouse_id
		GROUP BY sb.variant_id, sb.warehouse_id, sb.current_stock
		HAVING sb.current_stock != COALESCE(SUM(ml.quantity_delta), 0)
		ORDER BY sb.warehouse_id ASC, sb.variant_id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var discrepancies []usecases.ReconciliationDiscrepancy
	for rows.Next() {
		var d usecases.ReconciliationDiscrepancy
		if err := rows.Scan(&d.VariantID, &d.WarehouseID, &d.CurrentStock, &d.CalculatedStock, &d.Difference); err != nil {
			return nil, err
		}
		discrepancies = append(discrepancies, d)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return discrepancies, tx.Commit(ctx)
}

func (r *pgxInventoryRepository) CreateReconciliationAlert(ctx context.Context, warehouseID uuid.UUID, dedupKey string, payload []byte) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO alerts (alert_type, dedup_key, severity, payload)
		VALUES ('reconciliation_discrepancy', $1, 'critical', $2)
		ON CONFLICT (dedup_key) WHERE resolved_at IS NULL AND dedup_key IS NOT NULL DO NOTHING
	`, dedupKey, payload)
	if err != nil {
		return err
	}

	_, err = r.pool.Exec(ctx, `
		INSERT INTO outbox_events (event_type, dedup_key, payload, status)
		VALUES ('inventory.reconciliation_discrepancy', $1, $2, 'pending')
		ON CONFLICT (dedup_key) WHERE status = 'pending' AND dedup_key IS NOT NULL DO NOTHING
	`, dedupKey, payload)
	return err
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

func (t *pgxInventoryTxRepository) ReserveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key, requestHash string) (*usecases.IdempotencyRecord, bool, error) {
	var rec usecases.IdempotencyRecord
	var isNew bool
	err := t.tx.QueryRow(ctx, `
		INSERT INTO idempotency_keys (user_id, endpoint, key, request_hash, response_status, response_body, expires_at)
		VALUES ($1, $2, $3, $4, 0, '{}'::jsonb, now() + interval '24 hours')
		ON CONFLICT (user_id, endpoint, key) DO UPDATE
		SET key = EXCLUDED.key
		RETURNING (xmax = 0) AS is_new, response_status, response_body, request_hash
	`, userID, endpoint, key, requestHash).Scan(&isNew, &rec.ResponseStatus, &rec.ResponseBody, &rec.RequestHash)
	if err != nil {
		return nil, false, err
	}
	return &rec, isNew, nil
}

func (t *pgxInventoryTxRepository) SaveIdempotency(ctx context.Context, userID uuid.UUID, endpoint, key string, status int, body []byte) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE idempotency_keys
		SET response_status = $1, response_body = $2
		WHERE user_id = $3 AND endpoint = $4 AND key = $5
	`, status, body, userID, endpoint, key)
	return err
}

func (t *pgxInventoryTxRepository) GetWarehouseAllowNegative(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	var allowNegative bool
	err := t.tx.QueryRow(ctx, `
		SELECT allow_negative_stock FROM warehouses WHERE id = $1
	`, warehouseID).Scan(&allowNegative)
	if err != nil {
		return false, err
	}
	return allowNegative, nil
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

func (t *pgxInventoryTxRepository) UpdateStockBalanceByDelta(ctx context.Context, variantID, warehouseID uuid.UUID, delta int, updatedAt time.Time) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE stock_balances sb
		SET current_stock = sb.current_stock + $1,
		    updated_at = $2
		FROM warehouses w
		WHERE sb.warehouse_id = w.id
		  AND sb.variant_id = $3
		  AND sb.warehouse_id = $4
		  AND (w.allow_negative_stock OR sb.current_stock + $1 >= 0 OR $1 >= 0)
	`, delta, updatedAt, variantID, warehouseID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		// Distinguir sin stock de fila inexistente
		var exists bool
		_ = t.tx.QueryRow(ctx, `
			SELECT true FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
		`, variantID, warehouseID).Scan(&exists)
		if exists {
			return domain.ErrInsufficientStock
		}
		return domain.ErrMissingStockBalance
	}

	return nil
}

func (t *pgxInventoryTxRepository) GetMinStocks(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	if len(variantIDs) == 0 {
		return map[uuid.UUID]int{}, nil
	}
	rows, err := t.tx.Query(ctx, `
		SELECT variant_id, quantity
		FROM variant_min_stocks
		WHERE warehouse_id = $1 AND variant_id = ANY($2)
	`, warehouseID, variantIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	minStocks := make(map[uuid.UUID]int, len(variantIDs))
	for rows.Next() {
		var vID uuid.UUID
		var qty int
		if err := rows.Scan(&vID, &qty); err != nil {
			return nil, err
		}
		minStocks[vID] = qty
	}
	return minStocks, rows.Err()
}

func (t *pgxInventoryTxRepository) HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error) {
	if len(variantIDs) == 0 {
		return false, nil
	}
	var count int
	err := t.tx.QueryRow(ctx, `
		SELECT count(*)
		FROM movement_documents md
		JOIN movement_lines ml ON ml.document_id = md.id
		WHERE md.warehouse_id = $1 AND md.document_type = 'apertura' AND ml.variant_id = ANY($2)
	`, warehouseID, variantIDs).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (t *pgxInventoryTxRepository) CreateMovementDocument(ctx context.Context, doc *domain.MovementDocument) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO movement_documents (
			id, warehouse_id, document_type, reason_id, entry_date,
			supplier, reference_text, observations, reversal_of_id, user_id,
			cut_id, waste_reason_id, waste_observation, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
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
		doc.CutID,
		doc.WasteReasonID,
		doc.WasteObservation,
		doc.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "movement_documents_reversal_of_id_key" || doc.ReversalOfID != nil {
				return apperrors.NewWithMessage(apperrors.CodeConflict, "el documento ya fue revertido previamente")
			}
		}
		if errors.As(err, &pgErr) && pgErr.Code == "22001" {
			return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "texto excede longitud máxima permitida en base de datos")
		}
		return err
	}
	return nil
}

func (t *pgxInventoryTxRepository) CreateMovementLines(ctx context.Context, lines []domain.MovementLine) error {
	for _, l := range lines {
		_, err := t.tx.Exec(ctx, `
			INSERT INTO movement_lines (
				id, document_id, variant_id, warehouse_id, quantity_delta,
				is_unstocked_exit, reverses_line_id, parent_line_id, source_entry_line_id, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`,
			l.ID,
			l.DocumentID,
			l.VariantID,
			l.WarehouseID,
			l.QuantityDelta,
			l.IsUnstockedExit,
			l.ReversesLineID,
			l.ParentLineID,
			l.SourceEntryLineID,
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

func (t *pgxInventoryTxRepository) ResolveAlert(ctx context.Context, dedupKey string) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE alerts
		SET resolved_at = now()
		WHERE dedup_key = $1 AND resolved_at IS NULL
	`, dedupKey)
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

func (t *pgxInventoryTxRepository) CreateMovementLineCosts(ctx context.Context, costs []domain.MovementLineCost) error {
	for _, c := range costs {
		_, err := t.tx.Exec(ctx, `
			INSERT INTO movement_line_costs (id, line_id, unit_cost, registered_by, created_at)
			VALUES ($1, $2, $3, $4, $5)
		`, c.ID, c.LineID, c.UnitCost.FloatString(4), c.RegisteredBy, c.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return apperrors.New(apperrors.CodeCostAlreadyCompleted)
			}
			return err
		}
	}
	return nil
}

func (t *pgxInventoryTxRepository) CreateMovementLineCost(ctx context.Context, cost *domain.MovementLineCost) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO movement_line_costs (id, line_id, unit_cost, registered_by, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`, cost.ID, cost.LineID, cost.UnitCost.FloatString(4), cost.RegisteredBy, cost.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperrors.New(apperrors.CodeCostAlreadyCompleted)
		}
		return err
	}
	return nil
}

func (t *pgxInventoryTxRepository) GetMovementLineForCosting(ctx context.Context, lineID uuid.UUID) (*domain.MovementLineForCosting, error) {
	var info domain.MovementLineForCosting
	err := t.tx.QueryRow(ctx, `
		SELECT ml.id, ml.document_id, ml.warehouse_id, md.document_type,
		       EXISTS (SELECT 1 FROM movement_documents rev WHERE rev.reversal_of_id = md.id) AS is_reversed,
		       (mlc.id IS NOT NULL) AS has_cost
		FROM movement_lines ml
		JOIN movement_documents md ON md.id = ml.document_id
		LEFT JOIN movement_line_costs mlc ON mlc.line_id = ml.id
		WHERE ml.id = $1
	`, lineID).Scan(
		&info.LineID,
		&info.DocumentID,
		&info.WarehouseID,
		&info.DocumentType,
		&info.IsReversed,
		&info.HasCost,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.New(apperrors.CodeNotFound)
		}
		return nil, err
	}
	return &info, nil
}

// =============================================================================
// TRANSFERENCIAS Y CORTES (FASE 5A)
// =============================================================================

func (r *pgxInventoryRepository) GetTransferByID(ctx context.Context, id uuid.UUID) (*domain.Transfer, error) {
	var t domain.Transfer
	var statusStr string
	err := r.pool.QueryRow(ctx, `
		SELECT id, origin_warehouse_id, destination_warehouse_id, status,
		       dispatch_document_id, receive_document_id, cancel_document_id,
		       created_by, received_by, cancelled_by,
		       dispatched_at, received_at, cancelled_at
		FROM transfers
		WHERE id = $1
	`, id).Scan(
		&t.ID, &t.OriginWarehouseID, &t.DestinationWarehouseID, &statusStr,
		&t.DispatchDocumentID, &t.ReceiveDocumentID, &t.CancelDocumentID,
		&t.CreatedBy, &t.ReceivedBy, &t.CancelledBy,
		&t.DispatchedAt, &t.ReceivedAt, &t.CancelledAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	t.Status = domain.TransferStatus(statusStr)

	rows, err := r.pool.Query(ctx, `
		SELECT tl.id, tl.transfer_id, tl.variant_id, tl.quantity_dispatched,
		       tl.quantity_received, tl.difference_reason, tl.difference_observation,
		       tl.source_movement_line_id, tl.created_at,
		       mlc.unit_cost::text
		FROM transfer_lines tl
		LEFT JOIN movement_line_costs mlc ON mlc.line_id = tl.source_movement_line_id
		WHERE tl.transfer_id = $1
		ORDER BY tl.created_at ASC
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var l domain.TransferLine
		var diffReasonStr, diffObsStr, unitCostStr *string
		if err := rows.Scan(
			&l.ID, &l.TransferID, &l.VariantID, &l.QuantityDispatched,
			&l.QuantityReceived, &diffReasonStr, &diffObsStr,
			&l.SourceMovementLineID, &l.CreatedAt, &unitCostStr,
		); err != nil {
			return nil, err
		}
		if diffReasonStr != nil {
			reason := domain.DifferenceReason(*diffReasonStr)
			l.DifferenceReason = &reason
		}
		if diffObsStr != nil {
			l.DifferenceObservation = *diffObsStr
		}
		l.UnitCost = unitCostStr
		t.Lines = append(t.Lines, l)
	}

	return &t, rows.Err()
}

func (r *pgxInventoryRepository) ListTransfers(ctx context.Context, warehouseID *uuid.UUID, status *domain.TransferStatus, limit, offset int) ([]domain.Transfer, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `
		SELECT id, origin_warehouse_id, destination_warehouse_id, status,
		       dispatch_document_id, receive_document_id, cancel_document_id,
		       created_by, received_by, cancelled_by,
		       dispatched_at, received_at, cancelled_at
		FROM transfers
		WHERE ($1::uuid IS NULL OR origin_warehouse_id = $1 OR destination_warehouse_id = $1)
		  AND ($2::text IS NULL OR status = $2)
		ORDER BY dispatched_at DESC
		LIMIT $3 OFFSET $4
	`
	var statusParam *string
	if status != nil {
		s := string(*status)
		statusParam = &s
	}

	rows, err := r.pool.Query(ctx, query, warehouseID, statusParam, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var transfers []domain.Transfer
	for rows.Next() {
		var t domain.Transfer
		var statusStr string
		if err := rows.Scan(
			&t.ID, &t.OriginWarehouseID, &t.DestinationWarehouseID, &statusStr,
			&t.DispatchDocumentID, &t.ReceiveDocumentID, &t.CancelDocumentID,
			&t.CreatedBy, &t.ReceivedBy, &t.CancelledBy,
			&t.DispatchedAt, &t.ReceivedAt, &t.CancelledAt,
		); err != nil {
			return nil, err
		}
		t.Status = domain.TransferStatus(statusStr)
		transfers = append(transfers, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range transfers {
		lRows, err := r.pool.Query(ctx, `
			SELECT tl.id, tl.transfer_id, tl.variant_id, tl.quantity_dispatched,
			       tl.quantity_received, tl.difference_reason, tl.difference_observation,
			       tl.source_movement_line_id, tl.created_at,
			       mlc.unit_cost::text
			FROM transfer_lines tl
			LEFT JOIN movement_line_costs mlc ON mlc.line_id = tl.source_movement_line_id
			WHERE tl.transfer_id = $1
			ORDER BY tl.created_at ASC
		`, transfers[i].ID)
		if err != nil {
			return nil, err
		}
		for lRows.Next() {
			var l domain.TransferLine
			var diffReasonStr, diffObsStr, unitCostStr *string
			if err := lRows.Scan(
				&l.ID, &l.TransferID, &l.VariantID, &l.QuantityDispatched,
				&l.QuantityReceived, &diffReasonStr, &diffObsStr,
				&l.SourceMovementLineID, &l.CreatedAt, &unitCostStr,
			); err != nil {
				lRows.Close()
				return nil, err
			}
			if diffReasonStr != nil {
				reason := domain.DifferenceReason(*diffReasonStr)
				l.DifferenceReason = &reason
			}
			if diffObsStr != nil {
				l.DifferenceObservation = *diffObsStr
			}
			l.UnitCost = unitCostStr
			transfers[i].Lines = append(transfers[i].Lines, l)
		}
		lRows.Close()
	}

	return transfers, nil
}

func (r *pgxInventoryRepository) GetVariantForCut(ctx context.Context, variantID uuid.UUID) (*domain.CutPiece, error) {
	var typeID string
	var attrsRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT product_type_id, attributes
		FROM variants
		WHERE id = $1 AND is_active = true
	`, variantID).Scan(&typeID, &attrsRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	var attrsMap map[string]any
	if err := json.Unmarshal(attrsRaw, &attrsMap); err != nil {
		return nil, fmt.Errorf("error deserializando atributos de variante %s: %w", variantID, err)
	}

	stringAttrs := make(map[string]string, len(attrsMap))
	for k, v := range attrsMap {
		stringAttrs[k] = fmt.Sprintf("%v", v)
	}

	return &domain.CutPiece{
		VariantID:       variantID,
		ProductTypeCode: typeID,
		Attributes:      stringAttrs,
	}, nil
}

func (t *pgxInventoryTxRepository) CreateTransfer(ctx context.Context, tr *domain.Transfer) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO transfers (
			id, origin_warehouse_id, destination_warehouse_id, status,
			dispatch_document_id, created_by, dispatched_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, tr.ID, tr.OriginWarehouseID, tr.DestinationWarehouseID, string(tr.Status),
		tr.DispatchDocumentID, tr.CreatedBy, tr.DispatchedAt)
	if err != nil {
		return err
	}

	for _, l := range tr.Lines {
		_, err := t.tx.Exec(ctx, `
			INSERT INTO transfer_lines (
				id, transfer_id, variant_id, quantity_dispatched,
				source_movement_line_id, created_at
			) VALUES ($1, $2, $3, $4, $5, $6)
		`, l.ID, l.TransferID, l.VariantID, l.QuantityDispatched, l.SourceMovementLineID, l.CreatedAt)
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *pgxInventoryTxRepository) GetTransferForUpdate(ctx context.Context, id uuid.UUID) (*domain.Transfer, error) {
	var tr domain.Transfer
	var statusStr string
	err := t.tx.QueryRow(ctx, `
		SELECT id, origin_warehouse_id, destination_warehouse_id, status,
		       dispatch_document_id, receive_document_id, cancel_document_id,
		       created_by, received_by, cancelled_by,
		       dispatched_at, received_at, cancelled_at
		FROM transfers
		WHERE id = $1
		FOR UPDATE
	`, id).Scan(
		&tr.ID, &tr.OriginWarehouseID, &tr.DestinationWarehouseID, &statusStr,
		&tr.DispatchDocumentID, &tr.ReceiveDocumentID, &tr.CancelDocumentID,
		&tr.CreatedBy, &tr.ReceivedBy, &tr.CancelledBy,
		&tr.DispatchedAt, &tr.ReceivedAt, &tr.CancelledAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	tr.Status = domain.TransferStatus(statusStr)

	rows, err := t.tx.Query(ctx, `
		SELECT id, transfer_id, variant_id, quantity_dispatched,
		       quantity_received, difference_reason, difference_observation,
		       source_movement_line_id, created_at
		FROM transfer_lines
		WHERE transfer_id = $1
		ORDER BY created_at ASC
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var l domain.TransferLine
		var diffReasonStr, diffObsStr *string
		if err := rows.Scan(
			&l.ID, &l.TransferID, &l.VariantID, &l.QuantityDispatched,
			&l.QuantityReceived, &diffReasonStr, &diffObsStr,
			&l.SourceMovementLineID, &l.CreatedAt,
		); err != nil {
			return nil, err
		}
		if diffReasonStr != nil {
			reason := domain.DifferenceReason(*diffReasonStr)
			l.DifferenceReason = &reason
		}
		if diffObsStr != nil {
			l.DifferenceObservation = *diffObsStr
		}
		tr.Lines = append(tr.Lines, l)
	}

	return &tr, rows.Err()
}

func (t *pgxInventoryTxRepository) UpdateTransferStatus(ctx context.Context, id uuid.UUID, status domain.TransferStatus, docID *uuid.UUID, userID uuid.UUID, timestamp time.Time) error {
	if status == domain.TransferStatusRecibida {
		_, err := t.tx.Exec(ctx, `
			UPDATE transfers
			SET status = $2, receive_document_id = $3, received_by = $4, received_at = $5
			WHERE id = $1
		`, id, string(status), docID, userID, timestamp)
		return err
	}
	if status == domain.TransferStatusAnulada {
		_, err := t.tx.Exec(ctx, `
			UPDATE transfers
			SET status = $2, cancel_document_id = $3, cancelled_by = $4, cancelled_at = $5
			WHERE id = $1
		`, id, string(status), docID, userID, timestamp)
		return err
	}
	_, err := t.tx.Exec(ctx, `UPDATE transfers SET status = $2 WHERE id = $1`, id, string(status))
	return err
}

func (t *pgxInventoryTxRepository) UpdateTransferLinesReceived(ctx context.Context, transferID uuid.UUID, lines []domain.TransferLine) error {
	for _, l := range lines {
		var diffReasonStr *string
		if l.DifferenceReason != nil {
			s := string(*l.DifferenceReason)
			diffReasonStr = &s
		}
		_, err := t.tx.Exec(ctx, `
			UPDATE transfer_lines
			SET quantity_received = $3, difference_reason = $4, difference_observation = $5
			WHERE transfer_id = $1 AND variant_id = $2
		`, transferID, l.VariantID, l.QuantityReceived, diffReasonStr, l.DifferenceObservation)
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *pgxInventoryTxRepository) GetLatestIngressMovementLine(ctx context.Context, warehouseID, variantID uuid.UUID) (*uuid.UUID, error) {
	var lineID uuid.UUID
	err := t.tx.QueryRow(ctx, `
		SELECT ml.id
		FROM movement_lines ml
		JOIN movement_documents md ON md.id = ml.document_id
		WHERE ml.warehouse_id = $1 AND ml.variant_id = $2 AND ml.quantity_delta > 0
		ORDER BY ml.seq DESC
		LIMIT 1
	`, warehouseID, variantID).Scan(&lineID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &lineID, nil
}
