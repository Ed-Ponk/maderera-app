package identity_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/usecases"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestAuditLog_LoginEvents(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	email := "auditoria.login@madererasjt.pe"
	pass := "ClaveAudit2026!"
	hash, _ := auth.HashPassword(pass)

	userID := uuid.New()
	user := &domain.User{
		ID:                 userID,
		Email:              email,
		FullName:           "Usuario Auditoria",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)

	// 1. Login exitoso -> genera evento auth.login_success
	bodyOK, _ := json.Marshal(map[string]string{"email": email, "password": pass})
	reqOK := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(bodyOK))
	reqOK.Header.Set("Content-Type", "application/json")
	recOK := httptest.NewRecorder()
	env.Router.ServeHTTP(recOK, reqOK)

	if recOK.Code != http.StatusOK {
		t.Fatalf("login exitoso fallo con codigo %d", recOK.Code)
	}

	var countSuccess int
	err := env.Pool.QueryRow(env.Ctx,
		"SELECT count(*) FROM audit_log WHERE action = 'auth.login_success' AND entity_id = $1",
		userID.String(),
	).Scan(&countSuccess)
	if err != nil || countSuccess == 0 {
		t.Errorf("no se registro evento auth.login_success en audit_log: count=%d, err=%v", countSuccess, err)
	}

	// 2. Login fallido por credenciales invalidas -> genera evento auth.login_failed (invalid_credentials)
	bodyFail, _ := json.Marshal(map[string]string{"email": email, "password": "ClaveEquivocada999!"})
	reqFail := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(bodyFail))
	reqFail.Header.Set("Content-Type", "application/json")
	recFail := httptest.NewRecorder()
	env.Router.ServeHTTP(recFail, reqFail)

	if recFail.Code != http.StatusUnauthorized {
		t.Fatalf("login con clave incorrecta debio ser 401, obtuvo %d", recFail.Code)
	}

	var countFail int
	err = env.Pool.QueryRow(env.Ctx,
		"SELECT count(*) FROM audit_log WHERE action = 'auth.login_failed' AND (new_data->>'reason') = 'invalid_credentials'",
	).Scan(&countFail)
	if err != nil || countFail == 0 {
		t.Errorf("no se registro evento auth.login_failed con reason=invalid_credentials: count=%d, err=%v", countFail, err)
	}
}

func TestAuditLog_RoleAndWarehouseChanges(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, _ := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if len(warehouses) < 2 {
		t.Fatalf("se requieren al menos 2 sedes para la prueba")
	}
	warehouseA := warehouses[0].ID
	warehouseB := warehouses[1].ID

	userID := uuid.New()
	user := &domain.User{
		ID:                 userID,
		Email:              "cambio.alcance@madererasjt.pe",
		FullName:           "Usuario Alcance",
		PasswordHash:       "dummy_hash",
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{warehouseA})

	actorID := uuid.New()

	// Actualizar rol de 'ventas' a 'administrativo' y sedes de [A] a [A, B]
	err := env.Identity.UpdateUserScopeUC.Execute(env.Ctx, usecases.UpdateUserScopeInput{
		TargetUserID: userID,
		NewRole:      "administrativo",
		WarehouseIDs: []uuid.UUID{warehouseA, warehouseB},
		ActorID:      actorID,
		ActorRole:    "dueño",
		ClientIP:     "192.168.1.100",
		UserAgent:    "AuditTestBrowser/1.0",
	})
	if err != nil {
		t.Fatalf("error actualizando alcance de usuario: %v", err)
	}

	// Verificar registro en audit_log con action user.scope_updated
	var action, actorRole string
	var oldRole, newRole string
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT action, actor_role, old_data->>'role_id', new_data->>'role_id'
		FROM audit_log
		WHERE action = 'user.scope_updated' AND entity_id = $1
	`, userID.String()).Scan(&action, &actorRole, &oldRole, &newRole)

	if err != nil {
		t.Fatalf("no se encontro registro user.scope_updated en audit_log: %v", err)
	}

	if action != "user.scope_updated" || actorRole != "dueño" {
		t.Errorf("datos de cabecera de auditoria invalidos: action=%s, actorRole=%s", action, actorRole)
	}
	if oldRole != "ventas" || newRole != "administrativo" {
		t.Errorf("diff de roles incorrecto: old=%s, new=%s", oldRole, newRole)
	}
}

func TestAuditLog_SessionRevocations(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID := uuid.New()
	user := &domain.User{
		ID:                 userID,
		Email:              "revocacion.audit@madererasjt.pe",
		FullName:           "Usuario Revocacion",
		PasswordHash:       "dummy_hash",
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)

	actorID := uuid.New()
	err := env.Identity.RevokeSessionsUC.Execute(env.Ctx, usecases.RevokeSessionsInput{
		TargetUserID: userID,
		ActorID:      actorID,
		ActorRole:    "dueño",
		ClientIP:     "10.0.0.1",
		UserAgent:    "RevokeAudit/1.0",
	})
	if err != nil {
		t.Fatalf("error revocando sesiones: %v", err)
	}

	var countRevoke int
	err = env.Pool.QueryRow(env.Ctx,
		"SELECT count(*) FROM audit_log WHERE action = 'auth.sessions_revoked' AND entity_id = $1",
		userID.String(),
	).Scan(&countRevoke)
	if err != nil || countRevoke == 0 {
		t.Errorf("no se registro evento auth.sessions_revoked en audit_log: %v", err)
	}
}
