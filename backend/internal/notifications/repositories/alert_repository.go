package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"maderera/backend/internal/notifications/domain"
	apperrors "maderera/backend/platform/errors"
)

type AlertRepository interface {
	ListAlerts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, severity, alertType string, unresolvedOnly bool, limit, offset int) ([]domain.Alert, int, error)
	GetAlertByID(ctx context.Context, id uuid.UUID) (*domain.Alert, error)
	ResolveAlert(ctx context.Context, id uuid.UUID, resolvedBy uuid.UUID) error
	CountUnreadAlerts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID) (int, error)
	FetchPendingOutbox(ctx context.Context, limit int) ([]domain.OutboxEvent, error)
	MarkOutboxProcessed(ctx context.Context, ids []uuid.UUID) error
}

type pgxAlertRepository struct {
	pool *pgxpool.Pool
}

func NewAlertRepository(pool *pgxpool.Pool) AlertRepository {
	return &pgxAlertRepository{pool: pool}
}

func (r *pgxAlertRepository) ListAlerts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID, severity, alertType string, unresolvedOnly bool, limit, offset int) ([]domain.Alert, int, error) {
	whereClauses := []string{"1=1"}
	args := []any{}
	argIdx := 1

	if unresolvedOnly {
		whereClauses = append(whereClauses, "resolved_at IS NULL")
	}

	if warehouseID != nil {
		whereClauses = append(whereClauses, fmt.Sprintf("payload->>'warehouse_id' = $%d", argIdx))
		args = append(args, warehouseID.String())
		argIdx++
	} else if len(allowedWarehouseIDs) > 0 {
		whStrings := make([]string, len(allowedWarehouseIDs))
		for i, wid := range allowedWarehouseIDs {
			whStrings[i] = wid.String()
		}
		whereClauses = append(whereClauses, fmt.Sprintf("(payload->>'warehouse_id' IS NULL OR payload->>'warehouse_id' = ANY($%d))", argIdx))
		args = append(args, whStrings)
		argIdx++
	}

	if severity != "" {
		whereClauses = append(whereClauses, fmt.Sprintf("severity = $%d", argIdx))
		args = append(args, severity)
		argIdx++
	}

	if alertType != "" {
		if alertType == "stock_minimo" || alertType == "min_stock" {
			whereClauses = append(whereClauses, "(alert_type = 'stock_minimo' OR alert_type = 'min_stock')")
		} else if alertType == "stock_negativo" || alertType == "negative_stock" {
			whereClauses = append(whereClauses, "(alert_type = 'stock_negativo' OR alert_type = 'negative_stock')")
		} else {
			whereClauses = append(whereClauses, fmt.Sprintf("alert_type = $%d", argIdx))
			args = append(args, alertType)
			argIdx++
		}
	}

	whereSQL := strings.Join(whereClauses, " AND ")

	countQuery := fmt.Sprintf("SELECT count(*) FROM alerts WHERE %s", whereSQL)
	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	query := fmt.Sprintf(`
		SELECT id, alert_type, dedup_key, severity, payload, resolved_at, resolved_by, created_at, updated_at
		FROM alerts
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, argIdx, argIdx+1)
	args = append(args, limit, offset)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var alerts []domain.Alert
	for rows.Next() {
		var a domain.Alert
		var payloadBytes []byte
		err := rows.Scan(
			&a.ID,
			&a.AlertType,
			&a.DedupKey,
			&a.Severity,
			&payloadBytes,
			&a.ResolvedAt,
			&a.ResolvedBy,
			&a.CreatedAt,
			&a.UpdatedAt,
		)
		if err != nil {
			return nil, 0, err
		}
		if len(payloadBytes) > 0 {
			_ = json.Unmarshal(payloadBytes, &a.Payload)
		}
		alerts = append(alerts, a)
	}

	return alerts, total, rows.Err()
}

func (r *pgxAlertRepository) GetAlertByID(ctx context.Context, id uuid.UUID) (*domain.Alert, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, alert_type, dedup_key, severity, payload, resolved_at, resolved_by, created_at, updated_at
		FROM alerts
		WHERE id = $1
	`, id)

	var a domain.Alert
	var payloadBytes []byte
	err := row.Scan(
		&a.ID,
		&a.AlertType,
		&a.DedupKey,
		&a.Severity,
		&payloadBytes,
		&a.ResolvedAt,
		&a.ResolvedBy,
		&a.CreatedAt,
		&a.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.New(apperrors.CodeNotFound)
		}
		return nil, err
	}
	if len(payloadBytes) > 0 {
		_ = json.Unmarshal(payloadBytes, &a.Payload)
	}
	return &a, nil
}

func (r *pgxAlertRepository) ResolveAlert(ctx context.Context, id uuid.UUID, resolvedBy uuid.UUID) error {
	cmd, err := r.pool.Exec(ctx, `
		UPDATE alerts
		SET resolved_at = now(), resolved_by = $2, updated_at = now()
		WHERE id = $1 AND resolved_at IS NULL
	`, id, resolvedBy)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		// Verificar si ya estaba resuelta o no existe
		var exists bool
		_ = r.pool.QueryRow(ctx, "SELECT true FROM alerts WHERE id = $1", id).Scan(&exists)
		if !exists {
			return apperrors.New(apperrors.CodeNotFound)
		}
		// Ya resuelta: operación idempotente
		return nil
	}
	return nil
}

func (r *pgxAlertRepository) CountUnreadAlerts(ctx context.Context, warehouseID *uuid.UUID, allowedWarehouseIDs []uuid.UUID) (int, error) {
	whereClauses := []string{"resolved_at IS NULL"}
	args := []any{}
	argIdx := 1

	if warehouseID != nil {
		whereClauses = append(whereClauses, fmt.Sprintf("payload->>'warehouse_id' = $%d", argIdx))
		args = append(args, warehouseID.String())
		argIdx++
	} else if len(allowedWarehouseIDs) > 0 {
		whStrings := make([]string, len(allowedWarehouseIDs))
		for i, wid := range allowedWarehouseIDs {
			whStrings[i] = wid.String()
		}
		whereClauses = append(whereClauses, fmt.Sprintf("(payload->>'warehouse_id' IS NULL OR payload->>'warehouse_id' = ANY($%d))", argIdx))
		args = append(args, whStrings)
		argIdx++
	}

	query := fmt.Sprintf("SELECT count(*) FROM alerts WHERE %s", strings.Join(whereClauses, " AND "))
	var count int
	err := r.pool.QueryRow(ctx, query, args...).Scan(&count)
	return count, err
}

func (r *pgxAlertRepository) FetchPendingOutbox(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	if limit <= 0 {
		limit = 50
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, event_type, dedup_key, payload, status, created_at, processed_at
		FROM outbox_events
		WHERE status = 'pending'
		ORDER BY created_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []domain.OutboxEvent
	for rows.Next() {
		var e domain.OutboxEvent
		var payloadBytes []byte
		var statusStr string
		err := rows.Scan(
			&e.ID,
			&e.EventType,
			&e.DedupKey,
			&payloadBytes,
			&statusStr,
			&e.CreatedAt,
			&e.ProcessedAt,
		)
		if err != nil {
			return nil, err
		}
		e.Status = domain.OutboxStatus(statusStr)
		if len(payloadBytes) > 0 {
			_ = json.Unmarshal(payloadBytes, &e.Payload)
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (r *pgxAlertRepository) MarkOutboxProcessed(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	now := time.Now()
	_, err := r.pool.Exec(ctx, `
		UPDATE outbox_events
		SET status = 'published', processed_at = $2
		WHERE id = ANY($1)
	`, ids, now)
	return err
}
