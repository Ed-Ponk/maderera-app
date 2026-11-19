package inventory_test

import (
	"bytes"
	"database/sql"
	"sort"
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
		INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes)
		VALUES ($1, $2, $3, $4, '{"especie":"tornillo"}'::jsonb)
	`, variantID, prodID, prodType, "tablon:tornillo:"+variantID.String()[:8])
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

// 2. Verificación estricta de privilegios con has_table_privilege para maderera_app
func TestInventorySchema_TablePrivileges_HasTablePrivilegeExact(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	type privCheck struct {
		table     string
		privilege string
		expected  bool
	}

	checks := []privCheck{
		// Inmutables: solo SELECT e INSERT permitidos
		{"movement_documents", "SELECT", true},
		{"movement_documents", "INSERT", true},
		{"movement_documents", "UPDATE", false},
		{"movement_documents", "DELETE", false},
		{"movement_documents", "TRUNCATE", false},

		{"movement_lines", "SELECT", true},
		{"movement_lines", "INSERT", true},
		{"movement_lines", "UPDATE", false},
		{"movement_lines", "DELETE", false},
		{"movement_lines", "TRUNCATE", false},

		{"movement_line_costs", "SELECT", true},
		{"movement_line_costs", "INSERT", true},
		{"movement_line_costs", "UPDATE", false},
		{"movement_line_costs", "DELETE", false},
		{"movement_line_costs", "TRUNCATE", false},

		// Mutables operativas: SELECT, INSERT, UPDATE, DELETE permitidos
		{"stock_balances", "SELECT", true},
		{"stock_balances", "INSERT", true},
		{"stock_balances", "UPDATE", true},
		{"stock_balances", "DELETE", true},

		{"idempotency_keys", "SELECT", true},
		{"idempotency_keys", "INSERT", true},
		{"idempotency_keys", "UPDATE", true},
		{"idempotency_keys", "DELETE", true},
	}

	for _, c := range checks {
		var hasPriv bool
		err := env.Pool.QueryRow(env.Ctx, `
			SELECT has_table_privilege('maderera_app', $1, $2)
		`, c.table, c.privilege).Scan(&hasPriv)
		if err != nil {
			t.Fatalf("error verificando has_table_privilege('maderera_app', %s, %s): %v", c.table, c.privilege, err)
		}
		if hasPriv != c.expected {
			t.Errorf("has_table_privilege('maderera_app', %s, %s) = %v, esperado %v", c.table, c.privilege, hasPriv, c.expected)
		}
	}
}

// 3a. Inmutabilidad Capa 1: El rol maderera_app es rechazado con SQLSTATE 42501 (permission denied)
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

	docID := uuid.New()
	_, err = appDB.ExecContext(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id, observations)
		VALUES ($1, $2, 'ingreso', $3, 'Llegada camion')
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
			return
		}
		if ok := errorAsPgConn(err, &pgErr); ok && pgErr.Code == "42501" {
			return
		}
		t.Errorf("operacion %s debio retornar 42501 permission denied, obtuvo: %v", operation, err)
	}

	assertPermissionDenied("UPDATE movement_documents", `UPDATE movement_documents SET observations = 'x' WHERE id = $1`, docID)
	assertPermissionDenied("DELETE movement_documents", `DELETE FROM movement_documents WHERE id = $1`, docID)
	assertPermissionDenied("TRUNCATE movement_documents", `TRUNCATE TABLE movement_documents`)

	assertPermissionDenied("UPDATE movement_lines", `UPDATE movement_lines SET quantity_delta = 99 WHERE id = $1`, lineID)
	assertPermissionDenied("DELETE movement_lines", `DELETE FROM movement_lines WHERE id = $1`, lineID)
	assertPermissionDenied("TRUNCATE movement_lines", `TRUNCATE TABLE movement_lines`)

	assertPermissionDenied("UPDATE movement_line_costs", `UPDATE movement_line_costs SET unit_cost = 99 WHERE id = $1`, costID)
	assertPermissionDenied("DELETE movement_line_costs", `DELETE FROM movement_line_costs WHERE id = $1`, costID)
	assertPermissionDenied("TRUNCATE movement_line_costs", `TRUNCATE TABLE movement_line_costs`)
}

// 3b. Inmutabilidad Capa 2: Conexión maderera_migrator (con permisos de tabla) es rechazada por los Triggers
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

	assertTriggerBlocked("UPDATE movement_documents", `UPDATE movement_documents SET observations = 'y' WHERE id = $1`, docID)
	assertTriggerBlocked("DELETE movement_documents", `DELETE FROM movement_documents WHERE id = $1`, docID)
	assertTriggerBlocked("TRUNCATE movement_documents CASCADE", `TRUNCATE TABLE movement_documents CASCADE`)

	assertTriggerBlocked("UPDATE movement_lines", `UPDATE movement_lines SET quantity_delta = 50 WHERE id = $1`, lineID)
	assertTriggerBlocked("DELETE movement_lines", `DELETE FROM movement_lines WHERE id = $1`, lineID)
	assertTriggerBlocked("TRUNCATE movement_lines CASCADE", `TRUNCATE TABLE movement_lines CASCADE`)

	assertTriggerBlocked("UPDATE movement_line_costs", `UPDATE movement_line_costs SET unit_cost = 50 WHERE id = $1`, costID)
	assertTriggerBlocked("DELETE movement_line_costs", `DELETE FROM movement_line_costs WHERE id = $1`, costID)
	assertTriggerBlocked("TRUNCATE movement_line_costs", `TRUNCATE TABLE movement_line_costs`)
}

// 4. Test aislado: TRUNCATE sobre movement_line_costs sin CASCADE falla con el trigger
func TestInventorySchema_MovementLineCosts_TruncateBlockedWithoutCascade(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	migratorDB, err := sql.Open("pgx", env.DB.DatabaseURLMigrator)
	if err != nil {
		t.Fatalf("error conectando como maderera_migrator: %v", err)
	}
	defer migratorDB.Close()

	_, err = migratorDB.ExecContext(env.Ctx, `TRUNCATE TABLE movement_line_costs`)
	if err == nil {
		t.Fatal("TRUNCATE TABLE movement_line_costs sin CASCADE debio ser bloqueado por el trigger")
	}
	if !strings.Contains(err.Error(), "strictly immutable") {
		t.Errorf("esperaba error 'strictly immutable', obtuvo: %v", err)
	}
}

// 5. Coherencia de sede: transferencia permite sede distinta; ingreso lo prohibe
func TestInventorySchema_WarehouseConsistency_TransferAllowsDistinctAndIngressDoesNot(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, talaraID := createTestFixtures(t, env)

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

// 6. Reversión: trigger verifica delta opuesto, misma variante, misma sede y unicidad
func TestInventorySchema_ReversionValidation_TriggerEnforcesOppositeDelta(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, talaraID := createTestFixtures(t, env)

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

	// C. Variante distinta -> debe fallar
	otherVariantID := uuid.New()
	var prodID uuid.UUID
	var prodType string
	_ = env.Pool.QueryRow(env.Ctx, "SELECT id, product_type_id FROM products LIMIT 1").Scan(&prodID, &prodType)
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes)
		VALUES ($1, $2, $3, $4, '{"especie":"cedro"}'::jsonb)
	`, otherVariantID, prodID, prodType, "tablon:cedro:"+otherVariantID.String()[:8])

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, -25, $4)
	`, revDocID, otherVariantID, paitaID, origLineID)
	if err == nil {
		t.Fatal("debio rechazar reversion con variante distinta a la original")
	}
	if !strings.Contains(err.Error(), "must match original variant_id") {
		t.Errorf("esperaba error 'must match original variant_id', obtuvo: %v", err)
	}

	// D. Sede distinta (Talara en vez de Paita) -> debe fallar
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, -25, $4)
	`, revDocID, variantID, talaraID, origLineID)
	if err == nil {
		t.Fatal("debio rechazar reversion con sede distinta a la original")
	}

	// E. Reversión conforme (-25, misma variante, misma sede) -> éxito
	revLineID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta, reverses_line_id)
		VALUES ($1, $2, $3, $4, -25, $5)
	`, revLineID, revDocID, variantID, paitaID, origLineID)
	if err != nil {
		t.Fatalf("debio permitir reversion exacta: %v", err)
	}

	// F. Segunda reversión sobre la misma línea -> falla por UNIQUE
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
		t.Fatal("debio rechazar segunda reversion sobre la misma linea por UNIQUE")
	}
}

// 7. Trigger BEFORE UPDATE/INSERT en stock_balances defiende el saldo no negativo
func TestInventorySchema_StockBalances_TriggerRejectsNegativeBalanceWhenDisallowed(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	_, variantID, paitaID, talaraID := createTestFixtures(t, env)

	// Paita tiene allow_negative_stock = false por defecto
	// 1. Intento de INSERT con saldo negativo en Paita -> debe fallar por trigger
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock)
		VALUES ($1, $2, -5)
	`, variantID, paitaID)
	if err == nil {
		t.Fatal("debio rechazar saldo inicial negativo cuando allow_negative_stock = false")
	}
	if !strings.Contains(err.Error(), "stock balance cannot be negative") {
		t.Errorf("esperaba error 'stock balance cannot be negative', obtuvo: %v", err)
	}

	// 2. INSERT con saldo positivo -> éxito
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock)
		VALUES ($1, $2, 10)
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error insertando saldo positivo: %v", err)
	}

	// 3. Intento de UPDATE de positivo a negativo en Paita -> debe fallar por trigger
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE stock_balances SET current_stock = -1 WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID)
	if err == nil {
		t.Fatal("debio rechazar UPDATE a saldo negativo cuando allow_negative_stock = false")
	}

	// 4. Caso específico: cuando ya existe déficit (p. ej. por una salida forzada previa)
	// Para simular el saldo negativo existente, habilitamos temporalmente allow_negative, fijamos -10 y volvemos a false.
	_, err = env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = true WHERE id = $1`, paitaID)
	if err != nil {
		t.Fatalf("error habilitando allow_negative: %v", err)
	}
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE stock_balances SET current_stock = -10 WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error fijando saldo inicial en -10: %v", err)
	}
	_, err = env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = false WHERE id = $1`, paitaID)
	if err != nil {
		t.Fatalf("error deshabilitando allow_negative: %v", err)
	}

	// 4a. Empeorar déficit (-10 -> -15): debe RECHAZARSE (nuevo < anterior y negativo)
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE stock_balances SET current_stock = -15 WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID)
	if err == nil {
		t.Fatal("debio rechazar UPDATE que empeora el déficit (-10 a -15)")
	}

	// 4b. Mejorar déficit (-10 -> -4): debe PERMITIRSE (nuevo > anterior aunque sea negativo)
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE stock_balances SET current_stock = -4 WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("debio permitir regularizacion parcial que mejora el deficit (-10 a -4): %v", err)
	}

	// 4c. Regularización completa (-4 -> +5): debe PERMITIRSE
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE stock_balances SET current_stock = 5 WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("debio permitir regularizacion completa a saldo positivo: %v", err)
	}

	// 5. Activar allow_negative_stock = true en Talara -> UPDATE a negativo debe permitirse libremente
	_, err = env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = true WHERE id = $1`, talaraID)
	if err != nil {
		t.Fatalf("error configurando sede talara con allow_negative_stock: %v", err)
	}

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock)
		VALUES ($1, $2, -8)
	`, variantID, talaraID)
	if err != nil {
		t.Fatalf("debio permitir saldo negativo en sede con allow_negative_stock = true: %v", err)
	}
}

// 8. Alertas: deduplicación activa y rearmado tras resolverse
func TestInventorySchema_AlertsDeduplication_RearmsAfterResolution(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	dedupKey := "min_stock:variant_test:paita"

	alert1ID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (id, alert_type, dedup_key, severity, payload)
		VALUES ($1, 'min_stock_alert', $2, 'warning', '{"stock": 2}'::jsonb)
	`, alert1ID, dedupKey)
	if err != nil {
		t.Fatalf("error insertando primera alerta activa: %v", err)
	}

	// Misma clave mientras está activa -> debe fallar
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (alert_type, dedup_key, severity, payload)
		VALUES ('min_stock_alert', $1, 'warning', '{"stock": 1}'::jsonb)
	`, dedupKey)
	if err == nil {
		t.Fatal("debio fallar por deduplicacion activa")
	}

	// Resolver primera alerta
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE alerts 
		SET resolved_at = now(), updated_at = now() 
		WHERE id = $1
	`, alert1ID)
	if err != nil {
		t.Fatalf("error resolviendo alerta: %v", err)
	}

	// Rearmado: nueva alerta con la misma clave tras resolverse -> se inserta con éxito
	alert2ID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (id, alert_type, dedup_key, severity, payload)
		VALUES ($1, 'min_stock_alert', $2, 'warning', '{"stock": 0}'::jsonb)
	`, alert2ID, dedupKey)
	if err != nil {
		t.Fatalf("debio permitir nueva alerta (rearmado) tras resolver la anterior: %v", err)
	}
}

// 9. Outbox Events: deduplicación activa de eventos pendientes
func TestInventorySchema_OutboxDeduplication_ActiveAndProcessed(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	dedupKey := "outbox:negative_stock:paita:var1"

	event1ID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO outbox_events (id, event_type, dedup_key, payload, status)
		VALUES ($1, 'inventory.negative_stock', $2, '{"delta": -5}'::jsonb, 'pending')
	`, event1ID, dedupKey)
	if err != nil {
		t.Fatalf("error insertando evento outbox: %v", err)
	}

	// Segundo evento pendiente con misma clave -> debe fallar por índice parcial
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO outbox_events (event_type, dedup_key, payload, status)
		VALUES ('inventory.negative_stock', $1, '{"delta": -3}'::jsonb, 'pending')
	`, dedupKey)
	if err == nil {
		t.Fatal("debio fallar por deduplicacion en outbox_events con status = pending")
	}

	// Marcar evento como publicado
	_, err = env.Pool.Exec(env.Ctx, `
		UPDATE outbox_events SET status = 'published', processed_at = now() WHERE id = $1
	`, event1ID)
	if err != nil {
		t.Fatalf("error actualizando evento a published: %v", err)
	}

	// Insertar nuevo evento pendiente con la misma clave -> debe permitirse
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO outbox_events (event_type, dedup_key, payload, status)
		VALUES ('inventory.negative_stock', $1, '{"delta": -2}'::jsonb, 'pending')
	`, dedupKey)
	if err != nil {
		t.Fatalf("debio permitir nuevo evento outbox tras publicarse el anterior: %v", err)
	}
}

// 10. Idempotencia: dos peticiones simultáneas con barrera de canal (sin sleeps)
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

			_, _ = tx.Exec(env.Ctx, "SET LOCAL lock_timeout = '3s'")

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
				_ = tx.Commit(env.Ctx)
				results[idx] = 201
			} else {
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

	close(startGate)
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

// 11. ON CONFLICT sobre índice parcial de outbox_events debe repetir exactamente el predicado WHERE
func TestInventorySchema_OutboxDeduplication_OnConflictMatchingPredicate(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	dedupKey := "outbox:on_conflict_test"

	// 1. Insertar evento inicial
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO outbox_events (event_type, dedup_key, payload, status)
		VALUES ('test.event', $1, '{"n": 1}'::jsonb, 'pending')
	`, dedupKey)
	if err != nil {
		t.Fatalf("error insertando evento inicial: %v", err)
	}

	// 2. ON CONFLICT sin el predicado del índice parcial -> Debe fallar con SQLSTATE 42P10
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO outbox_events (event_type, dedup_key, payload, status)
		VALUES ('test.event', $1, '{"n": 2}'::jsonb, 'pending')
		ON CONFLICT (dedup_key) DO NOTHING
	`, dedupKey)
	if err == nil {
		t.Fatal("ON CONFLICT sin WHERE dedup_key IS NOT NULL AND status = 'pending' debio fallar con 42P10")
	}
	var pgErr *pgconn.PgError
	if errorAsPgConn(err, &pgErr) && pgErr.Code != "42P10" {
		t.Errorf("esperaba error 42P10 (invalid_column_reference / no unique constraint), obtuvo %s: %v", pgErr.Code, err)
	}

	// 3. ON CONFLICT repitiendo el predicado del índice parcial -> Debe operar con éxito haciendo DO NOTHING
	tag, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO outbox_events (event_type, dedup_key, payload, status)
		VALUES ('test.event', $1, '{"n": 2}'::jsonb, 'pending')
		ON CONFLICT (dedup_key) WHERE status = 'pending' AND dedup_key IS NOT NULL DO NOTHING
	`, dedupKey)
	if err != nil {
		t.Fatalf("ON CONFLICT con predicado exacto debio permitirse sin error: %v", err)
	}
	if tag.RowsAffected() != 0 {
		t.Errorf("esperaba 0 filas afectadas por DO NOTHING, obtuvo: %d", tag.RowsAffected())
	}
}

// 12. Verificación de que el orden de bytes en Go coincide exactamente con ORDER BY de PostgreSQL para UUIDs
func TestInventorySchema_UUIDByteOrderMatchesPostgresOrderBy(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// Generar 30 UUIDs aleatorios con distribución variada (incluyendo bytes altos >= 0x80)
	rawUUIDs := make([]uuid.UUID, 30)
	for i := 0; i < 30; i++ {
		rawUUIDs[i] = uuid.New()
	}

	// 1. Ordenar en Go usando bytes.Compare lexicográfico (orden canónico de ConsolidateLines)
	goSorted := make([]uuid.UUID, len(rawUUIDs))
	copy(goSorted, rawUUIDs)
	sort.Slice(goSorted, func(i, j int) bool {
		return bytes.Compare(goSorted[i][:], goSorted[j][:]) < 0
	})

	// 2. Ordenar en PostgreSQL mediante ORDER BY id ASC
	rows, err := env.Pool.Query(env.Ctx, `
		SELECT u FROM unnest($1::uuid[]) AS u ORDER BY u ASC
	`, rawUUIDs)
	if err != nil {
		t.Fatalf("error consultando orden de UUID en PostgreSQL: %v", err)
	}
	defer rows.Close()

	var pgSorted []uuid.UUID
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			t.Fatalf("error leyendo UUID de PostgreSQL: %v", err)
		}
		pgSorted = append(pgSorted, u)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("error iterando filas: %v", err)
	}

	if len(pgSorted) != len(goSorted) {
		t.Fatalf("longitud devuelta por postgres (%d) no coincide con go (%d)", len(pgSorted), len(goSorted))
	}

	// 3. Comparar posición a posición
	for i := 0; i < len(goSorted); i++ {
		if goSorted[i] != pgSorted[i] {
			t.Fatalf("discrepancia de orden en posicion %d: Go tiene %s, PostgreSQL ordeno %s",
				i, goSorted[i], pgSorted[i])
		}
	}
}

// 13. Migración 00005: requires_reference existe en movement_reasons y venta_mostrador = true
func TestInventorySchema_MovementReasons_RequiresReferenceColumn(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	var requiresRef bool
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT requires_reference FROM movement_reasons WHERE code = 'venta_mostrador'
	`).Scan(&requiresRef)
	if err != nil {
		t.Fatalf("error consultando requires_reference en venta_mostrador: %v", err)
	}
	if !requiresRef {
		t.Fatal("venta_mostrador debio tener requires_reference = true tras migracion 00005")
	}
}

// 14. Verificación exhaustiva de definiciones reales de alerts y outbox_events en PostgreSQL
func TestInventorySchema_AlertsAndOutboxSchemaDefinitions(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	foundAlertsDedup := false
	foundOutboxDedup := false

	for _, tbl := range []string{"alerts", "outbox_events"} {
		rows, err := env.Pool.Query(env.Ctx, `
			SELECT indexname, indexdef 
			FROM pg_indexes 
			WHERE tablename = $1 
			ORDER BY indexname
		`, tbl)
		if err != nil {
			t.Fatalf("error consultando indices de %s: %v", tbl, err)
		}
		for rows.Next() {
			var idxName, idxDef string
			if err := rows.Scan(&idxName, &idxDef); err != nil {
				t.Fatalf("error escaneando indice: %v", err)
			}
			t.Logf("TABLE %s -> INDEX %s: %s", tbl, idxName, idxDef)
			if idxName == "uq_alerts_active_dedup" {
				foundAlertsDedup = true
				if !strings.Contains(idxDef, "(dedup_key)") || !strings.Contains(idxDef, "resolved_at IS NULL") {
					t.Errorf("uq_alerts_active_dedup definicion inesperada: %s", idxDef)
				}
			}
			if idxName == "uq_outbox_active_dedup" {
				foundOutboxDedup = true
				if !strings.Contains(idxDef, "(dedup_key)") || !strings.Contains(idxDef, "'pending'") {
					t.Errorf("uq_outbox_active_dedup definicion inesperada: %s", idxDef)
				}
			}
		}
		rows.Close()
	}

	if !foundAlertsDedup {
		t.Fatal("TEST FALLIDO: indice requerido uq_alerts_active_dedup no existe en la tabla alerts")
	}
	if !foundOutboxDedup {
		t.Fatal("TEST FALLIDO: indice requerido uq_outbox_active_dedup no existe en la tabla outbox_events")
	}
}

// 15. Verificación de estructura real de movement_documents (\d movement_documents)
func TestInventorySchema_MovementDocumentsDefinition(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	rows, err := env.Pool.Query(env.Ctx, `
		SELECT column_name, data_type, is_nullable, column_default
		FROM information_schema.columns
		WHERE table_name = 'movement_documents'
		ORDER BY ordinal_position
	`)
	if err != nil {
		t.Fatalf("error consultando columnas: %v", err)
	}
	defer rows.Close()

	t.Log("--- COLUMNAS DE movement_documents ---")
	for rows.Next() {
		var col, dtype, nullable string
		var colDef *string
		if err := rows.Scan(&col, &dtype, &nullable, &colDef); err != nil {
			t.Fatalf("scan error: %v", err)
		}
		defStr := "NULL"
		if colDef != nil {
			defStr = *colDef
		}
		t.Logf("Column: %-16s | Type: %-25s | Nullable: %-5s | Default: %s", col, dtype, nullable, defStr)
	}

	cRows, err := env.Pool.Query(env.Ctx, `
		SELECT conname, pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE conrelid = 'movement_documents'::regclass
		ORDER BY conname
	`)
	if err != nil {
		t.Fatalf("error consultando constraints: %v", err)
	}
	defer cRows.Close()

	t.Log("--- RESTRICCIONES DE movement_documents ---")
	for cRows.Next() {
		var conname, condef string
		if err := cRows.Scan(&conname, &condef); err != nil {
			t.Fatalf("scan error: %v", err)
		}
		t.Logf("Constraint: %-35s | Def: %s", conname, condef)
	}
}

func errorAsPgConn(err error, target **pgconn.PgError) bool {
	if pgErr, ok := err.(*pgconn.PgError); ok {
		*target = pgErr
		return true
	}
	return false
}
