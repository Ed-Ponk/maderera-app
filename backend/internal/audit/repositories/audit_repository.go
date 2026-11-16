package repositories

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"maderera/backend/internal/audit/domain"
	"maderera/backend/platform/db"
)

type AuditRepository interface {
	Insert(ctx context.Context, entry *domain.AuditEntry) error
	InsertTx(ctx context.Context, tx db.Tx, entry *domain.AuditEntry) error
}

type pgxAuditRepository struct {
	pool *pgxpool.Pool
}

func NewAuditRepository(pool *pgxpool.Pool) AuditRepository {
	return &pgxAuditRepository{pool: pool}
}

func (r *pgxAuditRepository) Insert(ctx context.Context, entry *domain.AuditEntry) error {
	var oldJSON, newJSON []byte
	var err error

	if entry.OldData != nil {
		oldJSON, err = json.Marshal(entry.OldData)
		if err != nil {
			return fmt.Errorf("error serializando old_data: %w", err)
		}
	}

	if entry.NewData != nil {
		newJSON, err = json.Marshal(entry.NewData)
		if err != nil {
			return fmt.Errorf("error serializando new_data: %w", err)
		}
	}

	query := `
		INSERT INTO audit_log (
			action, actor_id, actor_role, ip_address, user_agent,
			entity_type, entity_id, warehouse_id, old_data, new_data
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`

	_, err = r.pool.Exec(ctx, query,
		entry.Action,
		entry.ActorID,
		entry.ActorRole,
		entry.IPAddress,
		entry.UserAgent,
		entry.EntityType,
		entry.EntityID,
		entry.WarehouseID,
		oldJSON,
		newJSON,
	)
	if err != nil {
		return fmt.Errorf("error insertando en audit_log: %w", err)
	}

	return nil
}

func (r *pgxAuditRepository) InsertTx(ctx context.Context, tx db.Tx, entry *domain.AuditEntry) error {
	var oldJSON, newJSON []byte
	var err error

	if entry.OldData != nil {
		oldJSON, err = json.Marshal(entry.OldData)
		if err != nil {
			return fmt.Errorf("error serializando old_data: %w", err)
		}
	}

	if entry.NewData != nil {
		newJSON, err = json.Marshal(entry.NewData)
		if err != nil {
			return fmt.Errorf("error serializando new_data: %w", err)
		}
	}

	query := `
		INSERT INTO audit_log (
			action, actor_id, actor_role, ip_address, user_agent,
			entity_type, entity_id, warehouse_id, old_data, new_data
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`

	_, err = tx.Exec(ctx, query,
		entry.Action,
		entry.ActorID,
		entry.ActorRole,
		entry.IPAddress,
		entry.UserAgent,
		entry.EntityType,
		entry.EntityID,
		entry.WarehouseID,
		oldJSON,
		newJSON,
	)
	if err != nil {
		return fmt.Errorf("error insertando en audit_log con tx: %w", err)
	}

	return nil
}
