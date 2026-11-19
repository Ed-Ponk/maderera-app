package repositories

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresMovementChecker consulta la tabla inmutable movement_lines para verificar si una variante
// tiene movimientos históricos registrados en el kardex, bloqueando mutaciones de atributos.
type PostgresMovementChecker struct {
	pool *pgxpool.Pool
}

func NewPostgresMovementChecker(pool *pgxpool.Pool) *PostgresMovementChecker {
	return &PostgresMovementChecker{pool: pool}
}

func (c *PostgresMovementChecker) HasMovements(ctx context.Context, variantID uuid.UUID) (bool, error) {
	var exists bool
	err := c.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM movement_lines WHERE variant_id = $1
		)
	`, variantID).Scan(&exists)
	return exists, err
}
