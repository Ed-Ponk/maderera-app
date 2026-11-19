package inventory_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
	"maderera/backend/internal/inventory/repositories"
	"maderera/backend/internal/inventory/usecases"
	"maderera/backend/tests/integration/testhelper"
)

// TestStockBalance_ApplyDelta_GoVsSQL_Parity ejecuta exactamente la misma batería de casos
// sobre el método Go en memoria (StockBalance.ApplyDelta) y sobre la sentencia SQL atómica
// de PostgreSQL (UpdateStockBalanceByDelta), garantizando paridad matemática y de comportamiento
// estricta entre el modelo de dominio y la persistencia relacional.
func TestStockBalance_ApplyDelta_GoVsSQL_Parity(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	now := time.Now().UTC().Truncate(time.Microsecond)

	testCases := []struct {
		name          string
		initialStock  int
		delta         int
		allowNegative bool
		expectSuccess bool
		expectedStock int
	}{
		{
			name:          "1. Incremento positivo en sede sin descubierto",
			initialStock:  10,
			delta:         5,
			allowNegative: false,
			expectSuccess: true,
			expectedStock: 15,
		},
		{
			name:          "2. Decremento con stock suficiente en sede sin descubierto",
			initialStock:  10,
			delta:         -4,
			allowNegative: false,
			expectSuccess: true,
			expectedStock: 6,
		},
		{
			name:          "3. Decremento que deja saldo exactamente en cero en sede sin descubierto",
			initialStock:  10,
			delta:         -10,
			allowNegative: false,
			expectSuccess: true,
			expectedStock: 0,
		},
		{
			name:          "4. Decremento que causa saldo negativo en sede sin descubierto (rechazado)",
			initialStock:  10,
			delta:         -11,
			allowNegative: false,
			expectSuccess: false,
		},
		{
			name:          "5. Decremento que causa saldo negativo en sede con descubierto (permitido)",
			initialStock:  10,
			delta:         -15,
			allowNegative: true,
			expectSuccess: true,
			expectedStock: -5,
		},
		{
			name:          "6. Incremento positivo que mejora déficit preexistente en sede sin descubierto (permitido)",
			initialStock:  -5,
			delta:         3,
			allowNegative: false,
			expectSuccess: true,
			expectedStock: -2,
		},
		{
			name:          "7. Incremento positivo que extingue déficit preexistente a cero en sede sin descubierto",
			initialStock:  -5,
			delta:         5,
			allowNegative: false,
			expectSuccess: true,
			expectedStock: 0,
		},
		{
			name:          "8. Decremento que empeora déficit preexistente en sede sin descubierto (rechazado)",
			initialStock:  -5,
			delta:         -1,
			allowNegative: false,
			expectSuccess: false,
		},
		{
			name:          "9. Decremento que empeora déficit en sede con descubierto (permitido)",
			initialStock:  -5,
			delta:         -3,
			allowNegative: true,
			expectSuccess: true,
			expectedStock: -8,
		},
		{
			name:          "10. Delta neutro (cero) conserva saldo sin alteraciones",
			initialStock:  5,
			delta:         0,
			allowNegative: false,
			expectSuccess: true,
			expectedStock: 5,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// A. Ejecución en Go en memoria (ApplyDelta)
			goBalance, err := domain.NewStockBalance(uuid.New(), uuid.New(), tc.initialStock, now)
			if err != nil {
				t.Fatalf("error creando stock balance en memoria: %v", err)
			}
			goStock, goErr := goBalance.ApplyDelta(tc.delta, tc.allowNegative, now)

			// B. Ejecución en SQL PostgreSQL (UpdateStockBalanceByDelta)
			// Crear sede aislada para la prueba. Si la prueba requiere un saldo negativo inicial
			// en sede sin descubierto, se crea inicialmente con allow_negative_stock = true
			// para permitir el INSERT inicial, y luego se conmuta a false.
			warehouseID := uuid.New()
			initialAllowNeg := tc.allowNegative
			if tc.initialStock < 0 && !tc.allowNegative {
				initialAllowNeg = true
			}
			_, err = env.Pool.Exec(env.Ctx, `
				INSERT INTO warehouses (id, code, name, is_active, allow_negative_stock)
				VALUES ($1, $2, $3, true, $4)
			`, warehouseID, "W"+warehouseID.String()[:8], "Sede Paridad "+warehouseID.String()[:8], initialAllowNeg)
			if err != nil {
				t.Fatalf("error creando sede para prueba SQL: %v", err)
			}

			// Crear variante
			var prodID uuid.UUID
			_ = env.Pool.QueryRow(env.Ctx, "SELECT id FROM products LIMIT 1").Scan(&prodID)
			variantID := uuid.New()
			_, err = env.Pool.Exec(env.Ctx, `
				INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes)
				VALUES ($1, $2, 'tablon', $3, '{"especie":"cedro"}'::jsonb)
			`, variantID, prodID, "tablon:cedro:"+variantID.String()[:8])
			if err != nil {
				t.Fatalf("error creando variante para prueba SQL: %v", err)
			}

			// Sembrar saldo inicial en stock_balances
			_, err = env.Pool.Exec(env.Ctx, `
				INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
				VALUES ($1, $2, $3, $4)
			`, variantID, warehouseID, tc.initialStock, now)
			if err != nil {
				t.Fatalf("error sembrando saldo inicial en stock_balances: %v", err)
			}

			// Si la sede debía ser allow_negative_stock = false, conmutarla ahora
			if tc.initialStock < 0 && !tc.allowNegative {
				_, err = env.Pool.Exec(env.Ctx, `
					UPDATE warehouses SET allow_negative_stock = false WHERE id = $1
				`, warehouseID)
				if err != nil {
					t.Fatalf("error conmutando allow_negative_stock a false: %v", err)
				}
			}

			// Ejecutar la actualización en PostgreSQL dentro de transacción
			var sqlErr error
			_ = repo.ExecuteTransaction(env.Ctx, func(txRepo usecases.InventoryTxRepository) error {
				sqlErr = txRepo.UpdateStockBalanceByDelta(env.Ctx, variantID, warehouseID, tc.delta, now)
				return sqlErr
			})

			// C. Comparación exhaustiva de paridad Go vs SQL
			if tc.expectSuccess {
				if goErr != nil {
					t.Fatalf("Go ApplyDelta debio tener exito pero retorno error: %v", goErr)
				}
				if sqlErr != nil {
					t.Fatalf("SQL UpdateStockBalanceByDelta debio tener exito pero retorno error: %v", sqlErr)
				}
				if goStock != tc.expectedStock {
					t.Fatalf("Go resultado discrepa: esperado %d, obtenido %d", tc.expectedStock, goStock)
				}

				var sqlStock int
				_ = env.Pool.QueryRow(env.Ctx, `
					SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
				`, variantID, warehouseID).Scan(&sqlStock)

				if sqlStock != tc.expectedStock {
					t.Fatalf("SQL resultado discrepa: esperado %d, obtenido en BD %d", tc.expectedStock, sqlStock)
				}

				if goStock != sqlStock {
					t.Fatalf("DISCREPANCIA DE PARIDAD: Go (%d) != SQL (%d)", goStock, sqlStock)
				}
			} else {
				if !errors.Is(goErr, domain.ErrInsufficientStock) {
					t.Fatalf("Go ApplyDelta debio retornar ErrInsufficientStock, obtuvo: %v", goErr)
				}
				if !errors.Is(sqlErr, domain.ErrInsufficientStock) {
					t.Fatalf("SQL UpdateStockBalanceByDelta debio retornar ErrInsufficientStock, obtuvo: %v", sqlErr)
				}

				// Verificar que el saldo en BD permaneció inmutable
				var sqlStock int
				_ = env.Pool.QueryRow(env.Ctx, `
					SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
				`, variantID, warehouseID).Scan(&sqlStock)

				if sqlStock != tc.initialStock {
					t.Fatalf("El saldo en BD no debio mutar ante fallo: inicial %d, actual %d", tc.initialStock, sqlStock)
				}
			}
		})
	}
}
