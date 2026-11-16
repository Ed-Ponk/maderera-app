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

func NewStockBalance(variantID, warehouseID uuid.UUID, initialStock int, updatedAt time.Time) (*StockBalance, error) {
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
		UpdatedAt:    updatedAt,
	}, nil
}

// ApplyDelta aplica un incremento o decremento atómico sobre el saldo en memoria.
// Si allowNegative es false, se rechaza la operación con ErrInsufficientStock únicamente si
// el saldo resultante es negativo Y es menor que el saldo actual (empeora el déficit existente).
// Si el saldo resultante mejora un saldo negativo existente hacia cero (p. ej. de -10 a -4), se permite.
func (sb *StockBalance) ApplyDelta(delta int, allowNegative bool, updatedAt time.Time) (int, error) {
	if delta == 0 {
		return sb.CurrentStock, nil
	}

	resultingStock := sb.CurrentStock + delta
	if !allowNegative && resultingStock < 0 && resultingStock < sb.CurrentStock {
		return sb.CurrentStock, ErrInsufficientStock
	}

	sb.CurrentStock = resultingStock
	sb.UpdatedAt = updatedAt
	return sb.CurrentStock, nil
}

func (sb *StockBalance) IsNegative() bool {
	return sb.CurrentStock < 0
}
