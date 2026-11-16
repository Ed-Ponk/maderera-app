package domain_test

import (
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
)

func TestStockBalance_ApplyDelta(t *testing.T) {
	variantID := uuid.New()
	warehouseID := uuid.New()

	t.Run("creacion valida de balance", func(t *testing.T) {
		sb, err := domain.NewStockBalance(variantID, warehouseID, 50)
		if err != nil {
			t.Fatalf("error creando balance: %v", err)
		}
		if sb.CurrentStock != 50 {
			t.Errorf("esperaba saldo 50, obtuvo: %d", sb.CurrentStock)
		}
		if sb.IsNegative() {
			t.Error("saldo positivo no debe ser negativo")
		}
	})

	t.Run("incremento con delta positivo", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 20)
		newStock, err := sb.ApplyDelta(15, false)
		if err != nil {
			t.Fatalf("incremento fallo: %v", err)
		}
		if newStock != 35 || sb.CurrentStock != 35 {
			t.Errorf("esperaba saldo 35, obtuvo: %d", newStock)
		}
	})

	t.Run("decremento con saldo suficiente", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 20)
		newStock, err := sb.ApplyDelta(-12, false)
		if err != nil {
			t.Fatalf("decremento fallo: %v", err)
		}
		if newStock != 8 || sb.CurrentStock != 8 {
			t.Errorf("esperaba saldo 8, obtuvo: %d", newStock)
		}
	})

	t.Run("decremento rechazado si saldo insuficiente y allowNegative es false", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 5)
		newStock, err := sb.ApplyDelta(-10, false)
		if err != domain.ErrInsufficientStock {
			t.Errorf("esperaba ErrInsufficientStock, obtuvo: %v", err)
		}
		// Invariante: ante error el saldo no muta
		if newStock != 5 || sb.CurrentStock != 5 {
			t.Errorf("saldo no debio mutar ante error, esperado 5, obtenido: %d", sb.CurrentStock)
		}
	})

	t.Run("decremento permitido a negativo si allowNegative es true", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 3)
		newStock, err := sb.ApplyDelta(-8, true)
		if err != nil {
			t.Fatalf("salida sin stock debio permitirse con allowNegative true: %v", err)
		}
		if newStock != -5 || sb.CurrentStock != -5 {
			t.Errorf("esperaba saldo -5, obtuvo: %d", newStock)
		}
		if !sb.IsNegative() {
			t.Error("saldo -5 debe reportar IsNegative = true")
		}
	})

	t.Run("delta cero no altera el saldo", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 100)
		newStock, err := sb.ApplyDelta(0, false)
		if err != nil {
			t.Fatalf("delta cero no debe fallar: %v", err)
		}
		if newStock != 100 {
			t.Errorf("saldo debio permanecer en 100, obtuvo: %d", newStock)
		}
	})
}
