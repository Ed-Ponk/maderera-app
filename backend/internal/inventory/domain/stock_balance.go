package domain

import (
	"time"

	"github.com/google/uuid"
)

type StockBalance struct {
	VariantID    uuid.UUID
	WarehouseID  uuid.UUID
	CurrentStock int
	UpdatedAt    time.Time
}

func NewStockBalance(variantID, warehouseID uuid.UUID, initialStock int) (*StockBalance, error) {
	if variantID == uuid.Nil {
		return nil, ErrEmptyVariantID
	}
	if warehouseID == uuid.Nil {
		return nil, ErrEmptyWarehouseID
	}
	return &StockBalance{
		VariantID:    variantID,
		WarehouseID:  warehouseID,
		CurrentStock: initialStock,
		UpdatedAt:    time.Now().UTC(),
	}, nil
}

// ApplyDelta aplica un incremento o decremento atómico sobre el saldo en memoria.
// Si allowNegative es false y el saldo resultante es menor a cero, rechaza la operación con ErrInsufficientStock.
func (sb *StockBalance) ApplyDelta(delta int, allowNegative bool) (int, error) {
	if delta == 0 {
		return sb.CurrentStock, nil
	}

	resultingStock := sb.CurrentStock + delta
	if !allowNegative && resultingStock < 0 {
		return sb.CurrentStock, ErrInsufficientStock
	}

	sb.CurrentStock = resultingStock
	sb.UpdatedAt = time.Now().UTC()
	return sb.CurrentStock, nil
}

func (sb *StockBalance) IsNegative() bool {
	return sb.CurrentStock < 0
}
