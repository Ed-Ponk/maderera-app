package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
)

func TestStockBalance_ApplyDelta(t *testing.T) {
	variantID := uuid.New()
	warehouseID := uuid.New()
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

	t.Run("creacion valida de balance con time inyectado", func(t *testing.T) {
		sb, err := domain.NewStockBalance(variantID, warehouseID, 50, now)
		if err != nil {
			t.Fatalf("error creando balance: %v", err)
		}
		if sb.CurrentStock != 50 {
			t.Errorf("esperaba saldo 50, obtuvo: %d", sb.CurrentStock)
		}
		if sb.UpdatedAt != now {
			t.Errorf("esperaba updated_at inyectado %v, obtuvo: %v", now, sb.UpdatedAt)
		}
		if sb.IsNegative() {
			t.Error("saldo positivo no debe ser negativo")
		}
	})

	t.Run("incremento con delta positivo", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 20, now)
		later := now.Add(time.Hour)
		newStock, err := sb.ApplyDelta(15, false, later)
		if err != nil {
			t.Fatalf("incremento fallo: %v", err)
		}
		if newStock != 35 || sb.CurrentStock != 35 {
			t.Errorf("esperaba saldo 35, obtuvo: %d", newStock)
		}
		if sb.UpdatedAt != later {
			t.Errorf("esperaba updated_at actualizado a %v, obtuvo: %v", later, sb.UpdatedAt)
		}
	})

	t.Run("decremento con saldo suficiente", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 20, now)
		newStock, err := sb.ApplyDelta(-12, false, now)
		if err != nil {
			t.Fatalf("decremento fallo: %v", err)
		}
		if newStock != 8 || sb.CurrentStock != 8 {
			t.Errorf("esperaba saldo 8, obtuvo: %d", newStock)
		}
	})

	t.Run("decremento rechazado si saldo insuficiente y allowNegative es false", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 5, now)
		newStock, err := sb.ApplyDelta(-10, false, now)
		if !errors.Is(err, domain.ErrInsufficientStock) {
			t.Errorf("esperaba ErrInsufficientStock, obtuvo: %v", err)
		}
		// Invariante: ante error el saldo no muta
		if newStock != 5 || sb.CurrentStock != 5 {
			t.Errorf("saldo no debio mutar ante error, esperado 5, obtenido: %d", sb.CurrentStock)
		}
	})

	t.Run("decremento permitido a negativo si allowNegative es true", func(t *testing.T) {
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 3, now)
		newStock, err := sb.ApplyDelta(-8, true, now)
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
		sb, _ := domain.NewStockBalance(variantID, warehouseID, 100, now)
		newStock, err := sb.ApplyDelta(0, false, now)
		if err != nil {
			t.Fatalf("delta cero no debe fallar: %v", err)
		}
		if newStock != 100 {
			t.Errorf("saldo debio permanecer en 100, obtuvo: %d", newStock)
		}
	})

	t.Run("comportamiento con deficit existente cuando allowNegative es false", func(t *testing.T) {
		// Simular saldo previo en deficit (-10)
		sb, _ := domain.NewStockBalance(variantID, warehouseID, -10, now)

		// 1. Empeorar deficit (-10 + -5 = -15) -> debe rechazarse porque newStock < currentStock
		_, err := sb.ApplyDelta(-5, false, now)
		if !errors.Is(err, domain.ErrInsufficientStock) {
			t.Errorf("esperaba rechazar empeoramiento de deficit con ErrInsufficientStock, obtuvo: %v", err)
		}
		if sb.CurrentStock != -10 {
			t.Errorf("saldo no debio mutar tras rechazo, obtenido: %d", sb.CurrentStock)
		}

		// 2. Mejorar deficit (-10 + 6 = -4) -> debe permitirse porque newStock > currentStock
		newStock, err := sb.ApplyDelta(6, false, now)
		if err != nil {
			t.Fatalf("debio permitir regularizacion parcial de deficit: %v", err)
		}
		if newStock != -4 || sb.CurrentStock != -4 {
			t.Errorf("esperaba saldo -4 tras mejora, obtuvo: %d", newStock)
		}

		// 3. Regularizar completamente (-4 + 10 = +6) -> debe permitirse
		newStock, err = sb.ApplyDelta(10, false, now)
		if err != nil {
			t.Fatalf("debio permitir regularizacion completa a positivo: %v", err)
		}
		if newStock != 6 || sb.CurrentStock != 6 {
			t.Errorf("esperaba saldo +6 tras regularizacion completa, obtuvo: %d", newStock)
		}
	})
}
