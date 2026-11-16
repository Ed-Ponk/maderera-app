package identity_test

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"maderera/backend/tests/integration/testhelper"
)

func TestAuditLog_RolePermissions_AppCannotUpdateOrDelete(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// Conectar a PostgreSQL con el rol de aplicación con privilegios mínimos (maderera_app)
	appDB, err := sql.Open("pgx", env.DB.DatabaseURLApp)
	if err != nil {
		t.Fatalf("error conectando como maderera_app: %v", err)
	}
	defer appDB.Close()

	// 1. INSERT en audit_log -> Debe permitirse
	insertSQL := `
		INSERT INTO audit_log (action, entity_type, entity_id)
		VALUES ('test.action', 'test_entity', '123')
	`
	if _, err := appDB.ExecContext(env.Ctx, insertSQL); err != nil {
		t.Fatalf("maderera_app debio tener permiso de INSERT en audit_log, fallo con: %v", err)
	}

	// 2. SELECT en audit_log -> Debe permitirse
	selectSQL := `SELECT COUNT(*) FROM audit_log`
	var count int
	if err := appDB.QueryRowContext(env.Ctx, selectSQL).Scan(&count); err != nil {
		t.Fatalf("maderera_app debio tener permiso de SELECT en audit_log, fallo con: %v", err)
	}
	if count == 0 {
		t.Errorf("esperaba al menos 1 registro en audit_log")
	}

	// 3. UPDATE en audit_log -> Debe fallar por falta de permisos (SQLSTATE 42501)
	updateSQL := `UPDATE audit_log SET action = 'tampered' WHERE entity_type = 'test_entity'`
	_, err = appDB.ExecContext(env.Ctx, updateSQL)
	if err == nil {
		t.Fatal("maderera_app NO debio poder ejecutar UPDATE en audit_log, pero la consulta paso!")
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("esperaba error 'permission denied', obtuvo: %v", err)
	}

	// 4. DELETE en audit_log -> Debe fallar por falta de permisos (SQLSTATE 42501)
	deleteSQL := `DELETE FROM audit_log WHERE entity_type = 'test_entity'`
	_, err = appDB.ExecContext(env.Ctx, deleteSQL)
	if err == nil {
		t.Fatal("maderera_app NO debio poder ejecutar DELETE en audit_log, pero la consulta paso!")
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("esperaba error 'permission denied', obtuvo: %v", err)
	}

	// 5. TRUNCATE en audit_log -> Debe fallar por falta de permisos (SQLSTATE 42501)
	truncateSQL := `TRUNCATE TABLE audit_log`
	_, err = appDB.ExecContext(env.Ctx, truncateSQL)
	if err == nil {
		t.Fatal("maderera_app NO debio poder ejecutar TRUNCATE en audit_log, pero la consulta paso!")
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("esperaba error 'permission denied', obtuvo: %v", err)
	}

	// 6. ALTER TABLE en audit_log -> Debe fallar por no ser el owner (maderera_app no puede alterar la tabla de auditoria)
	alterSQL := `ALTER TABLE audit_log ADD COLUMN col_maliciosa TEXT`
	_, err = appDB.ExecContext(env.Ctx, alterSQL)
	if err == nil {
		t.Fatal("maderera_app NO debio poder alterar la estructura de audit_log!")
	}
	if !strings.Contains(err.Error(), "permission denied") && !strings.Contains(err.Error(), "must be owner") {
		t.Errorf("esperaba error de permisos en ALTER TABLE, obtuvo: %v", err)
	}

	// 7. DROP TABLE en audit_log -> Debe fallar por no ser el owner
	dropSQL := `DROP TABLE audit_log`
	_, err = appDB.ExecContext(env.Ctx, dropSQL)
	if err == nil {
		t.Fatal("maderera_app NO debio poder eliminar audit_log!")
	}
	if !strings.Contains(err.Error(), "permission denied") && !strings.Contains(err.Error(), "must be owner") {
		t.Errorf("esperaba error de permisos en DROP TABLE, obtuvo: %v", err)
	}

	// 8. Verificar que maderera_app NO tiene privilegios grantable ni de TRUNCATE/UPDATE/DELETE en el catálogo
	var hasTruncate, hasUpdate, hasDelete bool
	err = appDB.QueryRowContext(env.Ctx, `
		SELECT 
			has_table_privilege('maderera_app', 'audit_log', 'TRUNCATE'),
			has_table_privilege('maderera_app', 'audit_log', 'UPDATE'),
			has_table_privilege('maderera_app', 'audit_log', 'DELETE')
	`).Scan(&hasTruncate, &hasUpdate, &hasDelete)
	if err != nil {
		t.Fatalf("error verificando privilegios de tabla en catalogo: %v", err)
	}
	if hasTruncate || hasUpdate || hasDelete {
		t.Errorf("maderera_app posee privilegios prohibidos: truncate=%v, update=%v, delete=%v", hasTruncate, hasUpdate, hasDelete)
	}

	// 9. Verificar que ningun permiso otorgado a maderera_app es delegable (is_grantable = 'NO')
	var grantableCount int
	err = appDB.QueryRowContext(env.Ctx, `
		SELECT count(*) 
		FROM information_schema.role_table_grants 
		WHERE grantee = 'maderera_app' AND table_name = 'audit_log' AND is_grantable = 'YES'
	`).Scan(&grantableCount)
	if err != nil {
		t.Fatalf("error consultando information_schema: %v", err)
	}
	if grantableCount > 0 {
		t.Errorf("maderera_app tiene permisos con grant option sobre audit_log: count=%d", grantableCount)
	}
}
