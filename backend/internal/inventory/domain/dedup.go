package domain

import (
	"fmt"

	"github.com/google/uuid"
)

// DedupKeyNegativeStock genera la clave canónica de deduplicación para alertas y outbox de stock negativo.
func DedupKeyNegativeStock(warehouseID, variantID uuid.UUID) string {
	return fmt.Sprintf("negative_stock:%s:%s", warehouseID, variantID)
}

// DedupKeyRegularizedStock genera la clave canónica de deduplicación para eventos outbox de regularización de stock negativo.
func DedupKeyRegularizedStock(warehouseID, variantID uuid.UUID) string {
	return fmt.Sprintf("regularized_stock:%s:%s", warehouseID, variantID)
}

// DedupKeyMinStock genera la clave canónica de deduplicación para alertas y outbox de stock mínimo.
func DedupKeyMinStock(warehouseID, variantID uuid.UUID) string {
	return fmt.Sprintf("min_stock:%s:%s", warehouseID, variantID)
}

// DedupKeyReconciliation genera la clave canónica de deduplicación para discrepancias de conciliación.
func DedupKeyReconciliation(warehouseID, variantID uuid.UUID) string {
	return fmt.Sprintf("reconciliation:%s:%s", warehouseID, variantID)
}
