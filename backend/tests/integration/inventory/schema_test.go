package inventory_test

import (
	"database/sql"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"

	"maderera/backend/tests/integration/testhelper"
)

func createTestFixtures(t *testing.T, env *testhelper.TestEnv) (userID, variantID, paitaID, talaraID uuid.UUID) {
	t.Helper()
	userID = uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO users (id, email, full_name, password_hash, role_id)
		VALUES ($1, $2, 'Usuario Prueba', 'hash', 'dueño')
	`, userID, "test-"+userID.String()+"@madererasjt.pe")
	if err != nil {
		t.Fatalf("error creando usuario de prueba: %v", err)
	}

	var prodID uuid.UUID
	var prodType string
	err = env.Pool.QueryRow(env.Ctx, "SELECT id, product_type_id FROM products LIMIT 1").Scan(&prodID, &prodType)
	if err != nil {
		t.Fatalf("error obteniendo producto base: %v", err)
	}

	variantID = uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, sku, canonical_key, attributes)
		VALUES ($1, $2, $3, $4, $5, '{"especie":"tornillo"}'::jsonb)
	`, variantID, prodID, prodType, "SKU-"+variantID.String()[:8], "tablon:tornillo:"+variantID.String()[:8])
	if err != nil {
		t.Fatalf("error creando variante de prueba: %v", err)
	}

	err = env.Pool.QueryRow(env.Ctx, "SELECT id FROM warehouses WHERE code = 'PAITA'").Scan(&paitaID)
	if err != nil {
		t.Fatalf("error obteniendo sede paita: %v", err)
	}

	err = env.Pool.QueryRow(env.Ctx, "SELECT id FROM warehouses WHERE code = 'TALARA'").Scan(&talaraID)
	if err != nil {
		t.Fatalf("error obteniendo sede talara: %v", err)
	}

	return userID, variantID, paitaID, talaraID
}

func TestInventorySchema_TableOwnership_BelongsToMigrator(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	tables := []string{
		"movement_reasons",
		"movement_documents",
		"movement_lines",
		"movement_line_costs",
		"stock_balances",
		"variant_min_stocks",
		"outbox_events",
		"alerts",
		"idempotency_keys",
	}

	for _, table := range tables {
		var owner string
		err := env.Pool.QueryRow(env.Ctx, `
			SELECT tableowner 
			FROM pg_tables 
			WHERE schemaname = 'public' AND tablename = $1
		`, table).Scan(&owner)
		if err != nil {
			t.Fatalf("error verificando propietario de tabla %s: %v", table, err)
		}
		if owner != "maderera_migrator" {
			t.Errorf("tabla %s debe pertenecer a maderera_migrator, pertenece a: %s", table, owner)
		}
	}
}

func TestInventorySchema_Immutability_AppCannotUpdateDeleteOrTruncate(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	appDB, err := sql.Open("pgx", env.DB.DatabaseURLApp)
	if err != nil {
		t.Fatalf("error conectando como maderera_app: %v", err)
	}
	defer appDB.Close()

	// 1. Insertar documento y línea como maderera_app (debe permitirse)
	docID := uuid.New()
	_, err = appDB.ExecContext(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id, observations)
		VALUES ($1, $2, 'ingreso', $3, 'Llegada de camion')
	`, docID, paitaID, userID)
	if err != nil {
		t.Fatalf("maderera_app debio poder insertar movement_documents: %v", err)
	}

	lineID := uuid.New()
	_, err = appDB.ExecContext(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, $4, 15)
	`, lineID, docID, variantID, paitaID)
	if err != nil {
		t.Fatalf("maderera_app debio poder insertar movement_lines: %v", err)
	}

	// 2. Intentos de UPDATE en movement_documents -> debe fallar
	_, err = appDB.ExecContext(env.Ctx, `UPDATE movement_documents SET observations = 'editado' WHERE id = $1`, docID)
	if err == nil {
		t.Fatal("maderera_app NO debio poder hacer UPDATE en movement_documents")
	}
	if !strings.Contains(err.Error(), "permission denied") && !strings.Contains(err.Error(), "strictly immutable") {
		t.Errorf("error inesperado en UPDATE movement_documents: %v", err)
	}

	// 3. Intentos de DELETE en movement_documents -> debe fallar
	_, err = appDB.ExecContext(env.Ctx, `DELETE FROM movement_documents WHERE id = $1`, docID)
	if err == nil {
		t.Fatal("maderera_app NO debio poder hacer DELETE en movement_documents")
	}

	// 4. Intentos de UPDATE en movement_lines -> debe fallar
	_, err = appDB.ExecContext(env.Ctx, `UPDATE movement_lines SET quantity_delta = 99 WHERE id = $1`, lineID)
	if err == nil {
		t.Fatal("maderera_app NO debio poder hacer UPDATE en movement_lines")
	}

	// 5. Intentos de DELETE en movement_lines -> debe fallar
	_, err = appDB.ExecContext(env.Ctx, `DELETE FROM movement_lines WHERE id = $1`, lineID)
	if err == nil {
		t.Fatal("maderera_app NO debio poder hacer DELETE en movement_lines")
	}

	// 6. Intentos de TRUNCATE en movement_lines -> debe fallar
	_, err = appDB.ExecContext(env.Ctx, `TRUNCATE TABLE movement_lines`)
	if err == nil {
		t.Fatal("maderera_app NO debio poder hacer TRUNCATE en movement_lines")
	}

	// 7. Insertar en movement_line_costs y probar que tampoco se puede UPDATE/DELETE
	costID := uuid.New()
	_, err = appDB.ExecContext(env.Ctx, `
		INSERT INTO movement_line_costs (id, line_id, unit_cost, registered_by)
		VALUES ($1, $2, 12.5000, $3)
	`, costID, lineID, userID)
	if err != nil {
		t.Fatalf("maderera_app debio poder insertar en movement_line_costs: %v", err)
	}

	_, err = appDB.ExecContext(env.Ctx, `UPDATE movement_line_costs SET unit_cost = 99.0000 WHERE id = $1`, costID)
	if err == nil {
		t.Fatal("maderera_app NO debio poder hacer UPDATE en movement_line_costs")
	}

	_, err = appDB.ExecContext(env.Ctx, `DELETE FROM movement_line_costs WHERE id = $1`, costID)
	if err == nil {
		t.Fatal("maderera_app NO debio poder hacer DELETE en movement_line_costs")
	}

	// 8. Verificar que incluso con maderera_migrator los triggers impiden UPDATE/DELETE
	migratorDB, err := sql.Open("pgx", env.DB.DatabaseURLMigrator)
	if err != nil {
		t.Fatalf("error conectando como maderera_migrator: %v", err)
	}
	defer migratorDB.Close()

	_, err = migratorDB.ExecContext(env.Ctx, `UPDATE movement_documents SET observations = 'intento migrador' WHERE id = $1`, docID)
	if err == nil {
		t.Fatal("el trigger debio bloquear UPDATE incluso a maderera_migrator")
	}
	if !strings.Contains(err.Error(), "strictly immutable") {
		t.Errorf("esperaba excepcion de trigger 'strictly immutable', obtuvo: %v", err)
	}
}

func TestInventorySchema_WarehouseConsistency_TriggerEnforcesMatchingWarehouse(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, talaraID := createTestFixtures(t, env)

	// 1. Caso documento inexistente -> debe fallar
	nonExistentDocID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, 10)
	`, nonExistentDocID, variantID, paitaID)
	if err == nil {
		t.Fatal("debio fallar por documento inexistente")
	}
	if !strings.Contains(err.Error(), "does not exist") && !strings.Contains(err.Error(), "foreign key") {
		t.Errorf("error inesperado ante documento inexistente: %v", err)
	}

	// 2. Documento local (ingreso en Paita) con línea en Talara -> debe fallar
	docPaitaID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id)
		VALUES ($1, $2, 'ingreso', $3)
	`, docPaitaID, paitaID, userID)
	if err != nil {
		t.Fatalf("error insertando documento en Paita: %v", err)
	}

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, 10)
	`, docPaitaID, variantID, talaraID)
	if err == nil {
		t.Fatal("debio fallar insercion de linea con sede distinta en documento local")
	}
	if !strings.Contains(err.Error(), "must match document warehouse_id") {
		t.Errorf("esperaba error 'must match document warehouse_id', obtuvo: %v", err)
	}

	// 3. Documento local con línea en la misma sede (Paita con Paita) -> debe tener éxito
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, 10)
	`, docPaitaID, variantID, paitaID)
	if err != nil {
		t.Fatalf("debio permitir linea con misma sede que la cabecera: %v", err)
	}

	// 4. Documento de tipo 'transferencia': sede de cabecera Paita, pero línea en Talara -> debe permitirse (Fase 5)
	docTransfID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id)
		VALUES ($1, $2, 'transferencia', $3)
	`, docTransfID, paitaID, userID)
	if err != nil {
		t.Fatalf("error insertando documento transferencia: %v", err)
	}

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, 10)
	`, docTransfID, variantID, talaraID)
	if err != nil {
		t.Fatalf("documento transferencia debe permitir linea con sede distinta: %v", err)
	}
}

func TestInventorySchema_ReversionValidation_TriggerEnforcesOppositeDelta(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// 1. Crear documento original y línea original con delta +25
	origDocID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id)
		VALUES ($1, $2, 'ingreso', $3)
	`, origDocID, paitaID, userID)
	if err != nil {
		t.Fatalf("error creando documento original: %v", err)
	}

	origLineID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, $4, 25)
	`, origLineID, origDocID, variantID, paitaID)
	if err != nil {
		t.Fatalf("fallo creando linea original: %v", err)
	}

	// 2. Crear documento de reversión
	revDocID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, reversal_of_id, user_id)
		VALUES ($1, $2, 'reversion', $3, $4)
	`, revDocID, paitaID, origDocID, userID)
	if err != nil {
		t.Fatalf("fallo creando documento de reversion: %v", err)
	}

	// 3. Intento de reversión con delta incorrecto (+25 en vez de -25) -> debe fallar
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, 25, $4)
	`, revDocID, variantID, paitaID, origLineID)
	if err == nil {
		t.Fatal("debio rechazar linea de reversion con delta positivo")
	}
	if !strings.Contains(err.Error(), "must be exactly opposite") {
		t.Errorf("esperaba error 'must be exactly opposite', obtuvo: %v", err)
	}

	// 4. Intento de reversión con delta parcial (-10 en vez de -25) -> debe fallar
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, -10, $4)
	`, revDocID, variantID, paitaID, origLineID)
	if err == nil {
		t.Fatal("debio rechazar linea de reversion parcial")
	}

	// 5. Reversión exacta (-25) -> debe tener éxito
	revLineID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, $4, -25, $5)
	`, revLineID, revDocID, variantID, paitaID, origLineID)
	if err != nil {
		t.Fatalf("debio permitir reversion exacta con delta opuesto: %v", err)
	}

	// 6. Intento de revertir la misma línea original una segunda vez -> debe fallar por UNIQUE constraint
	anotherRevDocID := uuid.New()
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id)
		VALUES ($1, $2, 'reversion', $3)
	`, anotherRevDocID, paitaID, userID)

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, -25, $4)
	`, anotherRevDocID, variantID, paitaID, origLineID)
	if err == nil {
		t.Fatal("debio rechazar segunda reversion sobre la misma linea original por UNIQUE")
	}
	if !strings.Contains(err.Error(), "unique") && !strings.Contains(err.Error(), "reverses_line_id") {
		t.Errorf("esperaba violacion de clave unica en reverses_line_id, obtuvo: %v", err)
	}
}

func TestInventorySchema_AlertsDeduplication_ActiveAndResolved(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	dedupKey := "min_stock:variant_test:paita"

	// 1. Insertar primera alerta activa (resolved_at IS NULL)
	alert1ID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (id, alert_type, dedup_key, severity, payload)
		VALUES ($1, 'min_stock_alert', $2, 'warning', '{"stock": 2}'::jsonb)
	`, alert1ID, dedupKey)
	if err != nil {
		t.Fatalf("error insertando primera alerta activa: %v", err)
	}

	// 2. Intentar insertar una segunda alerta con la misma dedup_key mientras está activa -> debe fallar por UNIQUE
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (alert_type, dedup_key, severity, payload)
		VALUES ('min_stock_alert', $1, 'warning', '{"stock": 1}'::jsonb)
	`, dedupKey)
	if err == nil {
		t.Fatal("debio fallar por deduplicacion activa (misma dedup_key con resolved_at NULL)")
	}
	if !strings.Contains(err.Error(), "uq_alerts_active_dedup") && !strings.Contains(err.Error(), "duplicate key") {
		t.Errorf("esperaba violacion de indice unico activo, obtuvo: %v", err)
	}

	// 3. Resolver la primera alerta
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE alerts 
		SET resolved_at = now(), updated_at = now() 
		WHERE id = $1
	`, alert1ID)
	if err != nil {
		t.Fatalf("error resolviendo alerta: %v", err)
	}

	// 4. Insertar nueva alerta con la misma dedup_key tras ser resuelta -> debe permitirse sin bloqueo
	alert2ID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (id, alert_type, dedup_key, severity, payload)
		VALUES ($1, 'min_stock_alert', $2, 'warning', '{"stock": 0}'::jsonb)
	`, alert2ID, dedupKey)
	if err != nil {
		t.Fatalf("debio permitir nueva alerta tras resolver la anterior con misma dedup_key: %v", err)
	}
}

func TestInventorySchema_Idempotency_ConcurrentWaitAndReplay(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, _, _, _ := createTestFixtures(t, env)

	idempKey := "test-idemp-" + uuid.New().String()
	endpoint := "/api/v1/inventory/movements"
	hash := "sha256_mock_hash_12345"

	// Simular dos peticiones concurrentes disparadas exactamente a la vez
	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]int, 2)

	start := make(chan struct{})

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start

			tx, err := env.Pool.Begin(env.Ctx)
			if err != nil {
				errs[idx] = err
				return
			}
			defer tx.Rollback(env.Ctx)

			// Configurar lock_timeout corto para contención determinista
			_, _ = tx.Exec(env.Ctx, "SET LOCAL lock_timeout = '2s'")

			// Intentar insertar la clave de idempotencia
			res, err := tx.Exec(env.Ctx, `
				INSERT INTO idempotency_keys (user_id, endpoint, key, request_hash, response_status, response_body, expires_at)
				VALUES ($1, $2, $3, $4, 201, '{"status":"created"}'::jsonb, now() + interval '24 hours')
				ON CONFLICT (user_id, endpoint, key) DO NOTHING
			`, userID, endpoint, idempKey, hash)
			if err != nil {
				errs[idx] = err
				return
			}

			if res.RowsAffected() == 1 {
				// Este hilo ganó el insert y simula completar la transacción de negocio
				_ = tx.Commit(env.Ctx)
				results[idx] = 201
			} else {
				// El otro hilo detecta que no insertó filas (ya existe), lee la respuesta guardada
				var status int
				err = tx.QueryRow(env.Ctx, `
					SELECT response_status 
					FROM idempotency_keys 
					WHERE user_id = $1 AND endpoint = $2 AND key = $3
				`, userID, endpoint, idempKey).Scan(&status)
				if err != nil {
					errs[idx] = err
					return
				}
				results[idx] = status
			}
		}(i)
	}

	close(start)
	wg.Wait()

	// Verificar que ambos hilos terminaron con respuesta 201 sin errores no controlados
	successCount := 0
	for i := 0; i < 2; i++ {
		if errs[i] == nil && results[i] == 201 {
			successCount++
		}
	}
	if successCount != 2 {
		t.Fatalf("ambos hilos debieron resolver con exito (uno insertando, otro leyendo), obtenidos: res0=%d (err=%v), res1=%d (err=%v)",
			results[0], errs[0], results[1], errs[1])
	}
}
