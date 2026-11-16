package inventory_test

import (
	"database/sql"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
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

// 1. Verificación de propiedad: todas las tablas pertenecen a maderera_migrator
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

// 2a. Inmutabilidad Capa 1: El rol maderera_app es rechazado con SQLSTATE 42501 (permission denied)
func TestInventorySchema_Immutability_AppRolePermissionDenied_42501(t *testing.T) {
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

	// Preparar datos válidos usando INSERT (permitido para maderera_app)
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

	costID := uuid.New()
	_, err = appDB.ExecContext(env.Ctx, `
		INSERT INTO movement_line_costs (id, line_id, unit_cost, registered_by)
		VALUES ($1, $2, 12.5000, $3)
	`, costID, lineID, userID)
	if err != nil {
		t.Fatalf("maderera_app debio poder insertar en movement_line_costs: %v", err)
	}

	assertPermissionDenied := func(operation, query string, args ...any) {
		_, err := appDB.ExecContext(env.Ctx, query, args...)
		if err == nil {
			t.Fatalf("maderera_app debio fallar con error de permisos en %s", operation)
		}
		var pgErr *pgconn.PgError
		if strings.Contains(err.Error(), "permission denied") || (strings.Contains(err.Error(), "42501")) {
			return // Conforme
		}
		if ok := errorAsPgConn(err, &pgErr); ok && pgErr.Code == "42501" {
			return // Conforme
		}
		t.Errorf("operacion %s debio retornar 42501 permission denied, obtuvo: %v", operation, err)
	}

	// movement_documents
	assertPermissionDenied("UPDATE movement_documents", `UPDATE movement_documents SET observations = 'x' WHERE id = $1`, docID)
	assertPermissionDenied("DELETE movement_documents", `DELETE FROM movement_documents WHERE id = $1`, docID)
	assertPermissionDenied("TRUNCATE movement_documents", `TRUNCATE TABLE movement_documents`)

	// movement_lines
	assertPermissionDenied("UPDATE movement_lines", `UPDATE movement_lines SET quantity_delta = 99 WHERE id = $1`, lineID)
	assertPermissionDenied("DELETE movement_lines", `DELETE FROM movement_lines WHERE id = $1`, lineID)
	assertPermissionDenied("TRUNCATE movement_lines", `TRUNCATE TABLE movement_lines`)

	// movement_line_costs
	assertPermissionDenied("UPDATE movement_line_costs", `UPDATE movement_line_costs SET unit_cost = 99 WHERE id = $1`, costID)
	assertPermissionDenied("DELETE movement_line_costs", `DELETE FROM movement_line_costs WHERE id = $1`, costID)
	assertPermissionDenied("TRUNCATE movement_line_costs", `TRUNCATE TABLE movement_line_costs`)
}

// 2b. Inmutabilidad Capa 2: Conexión maderera_migrator (con permisos de tabla) es rechazada por los Triggers
func TestInventorySchema_Immutability_MigratorTriggerRejectsModifications(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	migratorDB, err := sql.Open("pgx", env.DB.DatabaseURLMigrator)
	if err != nil {
		t.Fatalf("error conectando como maderera_migrator: %v", err)
	}
	defer migratorDB.Close()

	docID := uuid.New()
	_, _ = migratorDB.ExecContext(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id, observations)
		VALUES ($1, $2, 'ingreso', $3, 'Doc migrador')
	`, docID, paitaID, userID)

	lineID := uuid.New()
	_, _ = migratorDB.ExecContext(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, $4, 20)
	`, lineID, docID, variantID, paitaID)

	costID := uuid.New()
	_, _ = migratorDB.ExecContext(env.Ctx, `
		INSERT INTO movement_line_costs (id, line_id, unit_cost, registered_by)
		VALUES ($1, $2, 15.0000, $3)
	`, costID, lineID, userID)

	assertTriggerBlocked := func(operation, query string, args ...any) {
		_, err := migratorDB.ExecContext(env.Ctx, query, args...)
		if err == nil {
			t.Fatalf("trigger debio bloquear %s a maderera_migrator", operation)
		}
		if !strings.Contains(err.Error(), "strictly immutable") {
			t.Errorf("operacion %s debio fallar con excepcion 'strictly immutable', obtuvo: %v", operation, err)
		}
	}

	// movement_documents
	assertTriggerBlocked("UPDATE movement_documents", `UPDATE movement_documents SET observations = 'y' WHERE id = $1`, docID)
	assertTriggerBlocked("DELETE movement_documents", `DELETE FROM movement_documents WHERE id = $1`, docID)
	assertTriggerBlocked("TRUNCATE movement_documents CASCADE", `TRUNCATE TABLE movement_documents CASCADE`)

	// movement_lines
	assertTriggerBlocked("UPDATE movement_lines", `UPDATE movement_lines SET quantity_delta = 50 WHERE id = $1`, lineID)
	assertTriggerBlocked("DELETE movement_lines", `DELETE FROM movement_lines WHERE id = $1`, lineID)
	assertTriggerBlocked("TRUNCATE movement_lines CASCADE", `TRUNCATE TABLE movement_lines CASCADE`)

	// movement_line_costs
	assertTriggerBlocked("UPDATE movement_line_costs", `UPDATE movement_line_costs SET unit_cost = 50 WHERE id = $1`, costID)
	assertTriggerBlocked("DELETE movement_line_costs", `DELETE FROM movement_line_costs WHERE id = $1`, costID)
	assertTriggerBlocked("TRUNCATE movement_line_costs", `TRUNCATE TABLE movement_line_costs`)
}

// 3. Coherencia de sede: transferencia permite sede distinta; ingreso lo prohibe
func TestInventorySchema_WarehouseConsistency_TransferAllowsDistinctAndIngressDoesNot(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, talaraID := createTestFixtures(t, env)

	// A. Documento local (ingreso en Paita) con línea en Talara -> debe fallar por trigger
	docIngressID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id)
		VALUES ($1, $2, 'ingreso', $3)
	`, docIngressID, paitaID, userID)
	if err != nil {
		t.Fatalf("error insertando documento ingreso: %v", err)
	}

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, 10)
	`, docIngressID, variantID, talaraID)
	if err == nil {
		t.Fatal("ingreso debio rechazar linea con sede distinta (Talara en doc de Paita)")
	}
	if !strings.Contains(err.Error(), "must match document warehouse_id") {
		t.Errorf("esperaba error 'must match document warehouse_id', obtuvo: %v", err)
	}

	// B. Documento de tipo transferencia: cabecera Paita, pero línea en Talara -> debe permitirse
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
		t.Fatalf("transferencia debe permitir linea con sede distinta: %v", err)
	}
}

// 4. Reversión: trigger verifica delta opuesto y unicidad
func TestInventorySchema_ReversionValidation_TriggerEnforcesOppositeDelta(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Crear documento y línea original (+25)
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

	revDocID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, reversal_of_id, user_id)
		VALUES ($1, $2, 'reversion', $3, $4)
	`, revDocID, paitaID, origDocID, userID)
	if err != nil {
		t.Fatalf("fallo creando documento de reversion: %v", err)
	}

	// A. Delta no opuesto (+25) -> debe fallar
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

	// B. Delta parcial (-10) -> debe fallar
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, -10, $4)
	`, revDocID, variantID, paitaID, origLineID)
	if err == nil {
		t.Fatal("debio rechazar linea de reversion parcial")
	}

	// C. Delta opuesto exacto (-25) -> debe tener éxito
	revLineID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, $4, -25, $5)
	`, revLineID, revDocID, variantID, paitaID, origLineID)
	if err != nil {
		t.Fatalf("debio permitir reversion exacta con delta opuesto: %v", err)
	}

	// D. Intento de revertir la misma línea original una segunda vez -> debe fallar por UNIQUE
	anotherRevDocID := uuid.New()
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id)
		VALUES ($1, $2, 'reversion', $3)
	`, anotherRevDocID, paitaID, userID)

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, $4, -25, $5)
	`, anotherRevDocID, variantID, paitaID, origLineID)
	if err == nil {
		t.Fatal("debio rechazar segunda reversion sobre la misma linea original por UNIQUE")
	}
}

// 5. Alertas: deduplicación activa e rearmado tras resolverse
func TestInventorySchema_AlertsDeduplication_RearmsAfterResolution(t *testing.T) {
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

	// 2. Intentar insertar una segunda alerta con la misma dedup_key mientras está activa -> debe fallar por UNIQUE parcial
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

	// 3. Resolver la primera alerta (simulando que el stock se recuperó o el dueño la atendió)
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE alerts 
		SET resolved_at = now(), updated_at = now() 
		WHERE id = $1
	`, alert1ID)
	if err != nil {
		t.Fatalf("error resolviendo alerta: %v", err)
	}

	// 4. Rearmado: nueva alerta con la misma dedup_key tras resolverse -> se inserta con éxito sin quedar bloqueada
	alert2ID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (id, alert_type, dedup_key, severity, payload)
		VALUES ($1, 'min_stock_alert', $2, 'warning', '{"stock": 0}'::jsonb)
	`, alert2ID, dedupKey)
	if err != nil {
		t.Fatalf("debio permitir nueva alerta (rearmado) tras resolver la anterior con misma dedup_key: %v", err)
	}
}

// 6. Idempotencia: dos peticiones simultáneas con barrera de canal (sin sleeps)
func TestInventorySchema_Idempotency_BarrierSimultaneousRequests_NoSleep(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, _, _, _ := createTestFixtures(t, env)

	idempKey := "barrier-idemp-" + uuid.New().String()
	endpoint := "/api/v1/inventory/movements"
	hash := "sha256_mock_hash_barrier"

	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]int, 2)

	// Barrera con canal para disparo exactamente simultáneo
	startGate := make(chan struct{})

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate // Espera determinista en la barrera

			tx, err := env.Pool.Begin(env.Ctx)
			if err != nil {
				errs[idx] = err
				return
			}
			defer tx.Rollback(env.Ctx)

			// Configurar lock_timeout para contención determinista
			_, _ = tx.Exec(env.Ctx, "SET LOCAL lock_timeout = '3s'")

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
				// Hilo ganador: simula completar la transacción de negocio
				_ = tx.Commit(env.Ctx)
				results[idx] = 201
			} else {
				// Hilo concurrente: lee la respuesta guardada y confirmada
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

	close(startGate) // Disparo instantáneo de ambos hilos
	wg.Wait()

	successCount := 0
	for i := 0; i < 2; i++ {
		if errs[i] == nil && results[i] == 201 {
			successCount++
		}
	}
	if successCount != 2 {
		t.Fatalf("ambos hilos debieron resolver con exito 201 simultaneamente con barrera, obtenidos: res0=%d (err=%v), res1=%d (err=%v)",
			results[0], errs[0], results[1], errs[1])
	}
}

func errorAsPgConn(err error, target **pgconn.PgError) bool {
	if pgErr, ok := err.(*pgconn.PgError); ok {
		*target = pgErr
		return true
	}
	return false
}
