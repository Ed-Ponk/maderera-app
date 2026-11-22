package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"maderera/backend/internal/imports/domain"
	apperrors "maderera/backend/platform/errors"
)

type BatchRepository interface {
	CreateBatch(ctx context.Context, batch *domain.ImportBatch) error
	GetBatchByID(ctx context.Context, id uuid.UUID) (*domain.ImportBatch, error)
	IsFileHashConfirmed(ctx context.Context, warehouseID uuid.UUID, fileHash string) (bool, error)
	CreateBatchRows(ctx context.Context, rows []domain.ImportBatchRow) error
	GetBatchRows(ctx context.Context, batchID uuid.UUID) ([]domain.ImportBatchRow, error)
	GetBatchSummary(ctx context.Context, batchID uuid.UUID) (*domain.ImportSummary, error)
	UpdateBatchStatus(ctx context.Context, batchID uuid.UUID, status domain.BatchStatus, confirmedBy *uuid.UUID, docID *uuid.UUID) error
	UpdateBatchRowsStatus(ctx context.Context, batchID uuid.UUID, status domain.RowStatus) error
}

type pgxBatchRepository struct {
	pool *pgxpool.Pool
}

func NewBatchRepository(pool *pgxpool.Pool) BatchRepository {
	return &pgxBatchRepository{pool: pool}
}

func (r *pgxBatchRepository) CreateBatch(ctx context.Context, batch *domain.ImportBatch) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO import_batches (
			id, warehouse_id, status, file_name, file_hash, business_date, created_by, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`,
		batch.ID,
		batch.WarehouseID,
		string(batch.Status),
		batch.FileName,
		batch.FileHash,
		batch.BusinessDate,
		batch.CreatedBy,
		batch.CreatedAt,
	)
	return err
}

func (r *pgxBatchRepository) GetBatchByID(ctx context.Context, id uuid.UUID) (*domain.ImportBatch, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id, warehouse_id, status, file_name, file_hash, business_date,
		       movement_document_id, created_by, created_at, confirmed_at, confirmed_by
		FROM import_batches
		WHERE id = $1
	`, id)

	var b domain.ImportBatch
	var statusStr string
	err := row.Scan(
		&b.ID,
		&b.WarehouseID,
		&statusStr,
		&b.FileName,
		&b.FileHash,
		&b.BusinessDate,
		&b.MovementDocumentID,
		&b.CreatedBy,
		&b.CreatedAt,
		&b.ConfirmedAt,
		&b.ConfirmedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperrors.New(apperrors.CodeNotFound)
		}
		return nil, err
	}
	b.Status = domain.BatchStatus(statusStr)
	return &b, nil
}

func (r *pgxBatchRepository) IsFileHashConfirmed(ctx context.Context, warehouseID uuid.UUID, fileHash string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT true
		FROM import_batches
		WHERE warehouse_id = $1 AND file_hash = $2 AND status = 'confirmado'
	`, warehouseID, fileHash).Scan(&exists)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return exists, nil
}

func (r *pgxBatchRepository) CreateBatchRows(ctx context.Context, rows []domain.ImportBatchRow) error {
	if len(rows) == 0 {
		return nil
	}

	for _, row := range rows {
		rawJSON, err := json.Marshal(row.RawData)
		if err != nil {
			return err
		}

		_, err = r.pool.Exec(ctx, `
			INSERT INTO import_batch_rows (
				batch_id, row_number, raw_data, status, error_message, variant_id, quantity, unit_cost
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`,
			row.BatchID,
			row.RowNumber,
			rawJSON,
			string(row.Status),
			row.ErrorMessage,
			row.VariantID,
			row.Quantity,
			row.UnitCost,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *pgxBatchRepository) GetBatchRows(ctx context.Context, batchID uuid.UUID) ([]domain.ImportBatchRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, batch_id, row_number, raw_data, status, error_message, variant_id, quantity, unit_cost
		FROM import_batch_rows
		WHERE batch_id = $1
		ORDER BY row_number ASC
	`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.ImportBatchRow
	for rows.Next() {
		var row domain.ImportBatchRow
		var rawBytes []byte
		var statusStr string
		var unitCostNum *float64
		err := rows.Scan(
			&row.ID,
			&row.BatchID,
			&row.RowNumber,
			&rawBytes,
			&statusStr,
			&row.ErrorMessage,
			&row.VariantID,
			&row.Quantity,
			&unitCostNum,
		)
		if err != nil {
			return nil, err
		}
		row.Status = domain.RowStatus(statusStr)
		if len(rawBytes) > 0 {
			_ = json.Unmarshal(rawBytes, &row.RawData)
		}
		if unitCostNum != nil {
			costStr := fmt.Sprintf("%.4f", *unitCostNum)
			row.UnitCost = &costStr
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *pgxBatchRepository) GetBatchSummary(ctx context.Context, batchID uuid.UUID) (*domain.ImportSummary, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT 
			count(*)::int AS total_rows,
			count(*) FILTER (WHERE status = 'valida' OR status = 'importada')::int AS valid_rows,
			count(*) FILTER (WHERE status = 'error')::int AS error_rows,
			COALESCE(sum(quantity) FILTER (WHERE status = 'valida' OR status = 'importada'), 0)::int AS total_pieces,
			COALESCE(sum(quantity * unit_cost) FILTER (WHERE status = 'valida' OR status = 'importada'), 0)::numeric(12,2) AS total_cost
		FROM import_batch_rows
		WHERE batch_id = $1
	`, batchID)

	var s domain.ImportSummary
	var totalCostNum float64
	err := row.Scan(
		&s.TotalRows,
		&s.ValidRows,
		&s.ErrorRows,
		&s.TotalPieces,
		&totalCostNum,
	)
	if err != nil {
		return nil, err
	}
	s.TotalCost = fmt.Sprintf("%.2f", totalCostNum)
	return &s, nil
}

func (r *pgxBatchRepository) UpdateBatchStatus(ctx context.Context, batchID uuid.UUID, status domain.BatchStatus, confirmedBy *uuid.UUID, docID *uuid.UUID) error {
	var confirmedAt *time.Time
	if confirmedBy != nil {
		now := time.Now()
		confirmedAt = &now
	}

	_, err := r.pool.Exec(ctx, `
		UPDATE import_batches
		SET status = $2, confirmed_at = $3, confirmed_by = $4, movement_document_id = $5
		WHERE id = $1
	`, batchID, string(status), confirmedAt, confirmedBy, docID)
	return err
}

func (r *pgxBatchRepository) UpdateBatchRowsStatus(ctx context.Context, batchID uuid.UUID, status domain.RowStatus) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE import_batch_rows
		SET status = $2
		WHERE batch_id = $1
	`, batchID, string(status))
	return err
}
