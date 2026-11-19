package usecases

import (
	"time"

	"github.com/google/uuid"
)

// StockBalanceDTO representa la vista de saldo de una variante en una sede para la capa de entrega/API.
// Garantiza que la respuesta nunca exponga costos, precios ni tipos de coma flotante.
type StockBalanceDTO struct {
	VariantID    uuid.UUID `json:"variant_id"`
	WarehouseID  uuid.UUID `json:"warehouse_id"`
	CurrentStock int       `json:"current_stock"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// ConsolidatedVariantStockDTO representa el saldo consolidado de una variante agregando las sedes permitidas.
// No contiene claves de costos ni valores derivados flotantes.
type ConsolidatedVariantStockDTO struct {
	VariantID         uuid.UUID         `json:"variant_id"`
	TotalStock        int               `json:"total_stock"`
	WarehouseBalances []StockBalanceDTO `json:"warehouse_balances"`
}
