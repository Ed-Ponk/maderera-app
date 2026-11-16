package domain

import (
	"context"

	"github.com/google/uuid"
)

// MovementChecker abstrae la verificación de existencia de movimientos históricos sobre una variante.
// Permite desacoplar el módulo de catálogo del motor de inventario (Fase 4).
type MovementChecker interface {
	HasMovements(ctx context.Context, variantID uuid.UUID) (bool, error)
}

// NullMovementChecker es la implementación por defecto en Fase 3.
// Siempre responde false (sin movimientos), ya que las tablas de movimientos se crean en Fase 4.
//
// TODO(fase-4): Reemplazar esta implementación por un adaptador real contra la tabla movement_lines
// del módulo inventory.
// Criterio de aceptación obligatorio de la Fase 4:
//  1. Reemplazar NullMovementChecker por PostgresMovementChecker consultando movement_lines.
//  2. Añadir prueba de integración verificando que si existen filas en movement_lines para variant_id,
//     la edición de atributos en la variante falle inmediatamente con 409 Conflict (variant_has_movements).
type NullMovementChecker struct{}

func NewNullMovementChecker() *NullMovementChecker {
	return &NullMovementChecker{}
}

func (c *NullMovementChecker) HasMovements(ctx context.Context, variantID uuid.UUID) (bool, error) {
	// En Fase 3 aún no existen movimientos registrados
	return false, nil
}
