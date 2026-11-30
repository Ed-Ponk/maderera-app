package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/usecases"
	"maderera/backend/platform/auth"
	"maderera/backend/platform/db"
	"maderera/backend/tests/integration/testhelper"
)

type failingInsertTxAuditRepo struct{}

func (f *failingInsertTxAuditRepo) Insert(_ context.Context, _ *auditDomain.AuditEntry) error {
	return errors.New("fallo simulado de auditoria")
}

func (f *failingInsertTxAuditRepo) InsertTx(_ context.Context, _ db.Tx, _ *auditDomain.AuditEntry) error {
	return errors.New("fallo simulado de auditoria en transaccion")
}

func extractRefreshCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "refresh_token" {
			return c
		}
	}
	return nil
}

func TestAuth_MustChangePassword_EnforcementAndPolicy(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes activas: %v", err)
	}
	warehouseID := warehouses[0].ID

	initialPass := "ClaveInicial2026!"
	initialHash, err := auth.HashPassword(initialPass)
	if err != nil {
		t.Fatalf("error hasheando clave inicial: %v", err)
	}

	userID := uuid.New()
	user := &domain.User{
		ID:                 userID,
		Email:              "nuevo.empleado@madererasjt.pe",
		FullName:           "Empleado Primer Inicio",
		PasswordHash:       initialHash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: true, // Debe cambiar contraseña
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}
	if err := env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{warehouseID}); err != nil {
		t.Fatalf("error asignando sede: %v", err)
	}

	// Iniciar Sesión 1 y Sesión 2 para verificar revocación transversal de sesiones
	loginReqBody, _ := json.Marshal(map[string]string{
		"email":    user.Email,
		"password": initialPass,
	})

	reqLogin1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginReqBody))
	reqLogin1.Header.Set("Content-Type", "application/json")
	recLogin1 := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogin1, reqLogin1)
	if recLogin1.Code != http.StatusOK {
		t.Fatalf("login sesion 1 debio ser 200, obtuvo %d: %s", recLogin1.Code, recLogin1.Body.String())
	}
	var session1 struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(recLogin1.Body).Decode(&session1); err != nil {
		t.Fatalf("error decodificando login 1: %v", err)
	}
	cookie1 := extractRefreshCookie(t, recLogin1)
	if cookie1 == nil || cookie1.Value == "" {
		t.Fatalf("login 1 debio emitir cookie refresh_token")
	}

	reqLogin2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginReqBody))
	reqLogin2.Header.Set("Content-Type", "application/json")
	recLogin2 := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogin2, reqLogin2)
	if recLogin2.Code != http.StatusOK {
		t.Fatalf("login sesion 2 debio ser 200, obtuvo %d: %s", recLogin2.Code, recLogin2.Body.String())
	}
	var session2 struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(recLogin2.Body).Decode(&session2); err != nil {
		t.Fatalf("error decodificando login 2: %v", err)
	}
	cookie2 := extractRefreshCookie(t, recLogin2)
	if cookie2 == nil || cookie2.Value == "" {
		t.Fatalf("login 2 debio emitir cookie refresh_token")
	}

	var oldFamily1 uuid.UUID
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT family_id FROM refresh_tokens WHERE token_hash = $1",
		usecases.HashTokenString(cookie1.Value),
	).Scan(&oldFamily1); err != nil {
		t.Fatalf("error consultando family_id de sesion 1: %v", err)
	}

	// 1. Intento de acceder a un recurso protegido con must_change_password = true -> 403 password_change_required
	reqProtected := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	reqProtected.Header.Set("Authorization", "Bearer "+session1.AccessToken)
	recProtected := httptest.NewRecorder()
	env.Router.ServeHTTP(recProtected, reqProtected)

	if recProtected.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 Forbidden mientras must_change_password=true, obtuvo %d: %s", recProtected.Code, recProtected.Body.String())
	}

	var errPayload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(recProtected.Body).Decode(&errPayload); err != nil {
		t.Fatalf("error decodificando error 403: %v", err)
	}
	if errPayload.Error.Code != "password_change_required" {
		t.Errorf("esperaba code 'password_change_required', obtuvo '%s'", errPayload.Error.Code)
	}

	// 2. Intento de cambio con contraseña que incumple la política mínima (<12 chars, ej. 10 chars) -> 400
	weakBody10, _ := json.Marshal(map[string]string{
		"current_password": initialPass,
		"new_password":     "ClaveDiez1!",
	})
	reqWeak10 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(weakBody10))
	reqWeak10.Header.Set("Authorization", "Bearer "+session1.AccessToken)
	reqWeak10.Header.Set("Content-Type", "application/json")
	recWeak10 := httptest.NewRecorder()
	env.Router.ServeHTTP(recWeak10, reqWeak10)
	if recWeak10.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 para clave de 10 caracteres que viola politica de 12 min, obtuvo %d: %s", recWeak10.Code, recWeak10.Body.String())
	}

	// 2b. Intento de cambio con clave de 14 chars pero sin símbolo -> 400
	noSymbolBody, _ := json.Marshal(map[string]string{
		"current_password": initialPass,
		"new_password":     "ClaveDoceSin12",
	})
	reqNoSymbol := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(noSymbolBody))
	reqNoSymbol.Header.Set("Authorization", "Bearer "+session1.AccessToken)
	reqNoSymbol.Header.Set("Content-Type", "application/json")
	recNoSymbol := httptest.NewRecorder()
	env.Router.ServeHTTP(recNoSymbol, reqNoSymbol)
	if recNoSymbol.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 para clave sin simbolo, obtuvo %d: %s", recNoSymbol.Code, recNoSymbol.Body.String())
	}

	// 2c. Intento fallido con contraseña actual incorrecta -> 400 y cero registros de auditoría
	wrongCurrentBody, _ := json.Marshal(map[string]string{
		"current_password": "ClaveIncorrecta2026!",
		"new_password":     "MiNuevaClaveSegura2026!",
	})
	reqWrongCurrent := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(wrongCurrentBody))
	reqWrongCurrent.Header.Set("Authorization", "Bearer "+session1.AccessToken)
	reqWrongCurrent.Header.Set("Content-Type", "application/json")
	recWrongCurrent := httptest.NewRecorder()
	env.Router.ServeHTTP(recWrongCurrent, reqWrongCurrent)
	if recWrongCurrent.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 para contraseña actual incorrecta, obtuvo %d: %s", recWrongCurrent.Code, recWrongCurrent.Body.String())
	}

	var auditCountBefore int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM audit_log WHERE action = 'auth.password_changed' AND entity_id = $1",
		userID.String(),
	).Scan(&auditCountBefore); err != nil {
		t.Fatalf("error consultando audit_log antes de cambio exitoso: %v", err)
	}
	if auditCountBefore != 0 {
		t.Fatalf("no debia registrarse auditoria tras intentos fallidos, obtuvo %d", auditCountBefore)
	}

	// 3. Cambio exitoso con clave robusta -> 200 OK con contrato de LoginResponse + nueva cookie Set-Cookie
	newPass := "MiNuevaClaveSegura2026!"
	validBody, _ := json.Marshal(map[string]string{
		"current_password": initialPass,
		"new_password":     newPass,
	})
	reqValid := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(validBody))
	reqValid.Header.Set("Authorization", "Bearer "+session1.AccessToken)
	reqValid.Header.Set("Content-Type", "application/json")
	recValid := httptest.NewRecorder()
	env.Router.ServeHTTP(recValid, reqValid)

	if recValid.Code != http.StatusOK {
		t.Fatalf("esperaba 200 al cambiar contrasena correctamente, obtuvo %d: %s", recValid.Code, recValid.Body.String())
	}

	var changeRes struct {
		AccessToken string `json:"access_token"`
		User        struct {
			ID                 string   `json:"id"`
			Email              string   `json:"email"`
			FullName           string   `json:"full_name"`
			Role               string   `json:"role"`
			MustChangePassword bool     `json:"must_change_password"`
			Warehouses         []string `json:"warehouses"`
		} `json:"user"`
	}
	if err := json.NewDecoder(recValid.Body).Decode(&changeRes); err != nil {
		t.Fatalf("error decodificando respuesta de change-password: %v", err)
	}
	if changeRes.AccessToken == "" || changeRes.AccessToken == session1.AccessToken {
		t.Fatalf("se esperaba un access_token nuevo tras change-password")
	}
	if changeRes.User.ID != userID.String() || changeRes.User.Email != user.Email || changeRes.User.Role != user.RoleID {
		t.Fatalf("payload de usuario inesperado tras change-password: %+v", changeRes.User)
	}
	if changeRes.User.MustChangePassword {
		t.Fatalf("user.must_change_password debio ser false en la respuesta de change-password")
	}
	if len(changeRes.User.Warehouses) != 1 || changeRes.User.Warehouses[0] != warehouseID.String() {
		t.Fatalf("user.warehouses esperado [%s], obtuvo %v", warehouseID.String(), changeRes.User.Warehouses)
	}

	claimsNew, err := auth.ValidateAccessToken(changeRes.AccessToken, env.Config.JWTSecret)
	if err != nil {
		t.Fatalf("el access_token nuevo debe ser valido: %v", err)
	}
	if claimsNew.TokenVersion != 2 {
		t.Fatalf("esperaba token_version=2 en el nuevo JWT, obtuvo %d", claimsNew.TokenVersion)
	}

	newCookie := extractRefreshCookie(t, recValid)
	if newCookie == nil || newCookie.Value == "" || newCookie.Value == cookie1.Value || newCookie.Value == cookie2.Value {
		t.Fatalf("change-password debio emitir una nueva cookie refresh_token distinta")
	}
	if newCookie.Path != "/api/v1/auth" || !newCookie.HttpOnly || newCookie.SameSite != http.SameSiteStrictMode || newCookie.MaxAge != 7*24*3600 {
		t.Fatalf("atributos de Set-Cookie no coinciden con login: %+v", newCookie)
	}

	// Verificar familia nueva distinta en BD
	var newFamilyID uuid.UUID
	var newTokenRevoked bool
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT family_id, is_revoked FROM refresh_tokens WHERE token_hash = $1",
		usecases.HashTokenString(newCookie.Value),
	).Scan(&newFamilyID, &newTokenRevoked); err != nil {
		t.Fatalf("error consultando nuevo refresh token en BD: %v", err)
	}
	if newFamilyID == oldFamily1 {
		t.Fatalf("la nueva sesion debio crear una familia distinta a %s", oldFamily1)
	}
	if newTokenRevoked {
		t.Fatalf("el nuevo refresh token no debe estar revocado")
	}

	// Verificar que la auditoria se registró exactamente 1 vez tras completar el cambio
	var auditCountAfter int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM audit_log WHERE action = 'auth.password_changed' AND entity_id = $1",
		userID.String(),
	).Scan(&auditCountAfter); err != nil {
		t.Fatalf("error consultando audit_log tras cambio exitoso: %v", err)
	}
	if auditCountAfter != 1 {
		t.Fatalf("esperaba 1 registro auth.password_changed en audit_log, obtuvo %d", auditCountAfter)
	}

	// 4. El nuevo access_token emitido por change-password funciona inmediatamente -> 200 OK
	reqWithNew := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	reqWithNew.Header.Set("Authorization", "Bearer "+changeRes.AccessToken)
	recWithNew := httptest.NewRecorder()
	env.Router.ServeHTTP(recWithNew, reqWithNew)
	if recWithNew.Code != http.StatusOK {
		t.Fatalf("el nuevo access_token debio permitir operar inmediatamente (200), obtuvo %d: %s", recWithNew.Code, recWithNew.Body.String())
	}

	// 5. El access_token anterior (sesion 1) es rechazado inmediatamente (token_version viejo) -> 401 session_revoked
	reqOldAccess := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	reqOldAccess.Header.Set("Authorization", "Bearer "+session1.AccessToken)
	recOldAccess := httptest.NewRecorder()
	env.Router.ServeHTTP(recOldAccess, reqOldAccess)
	if recOldAccess.Code != http.StatusUnauthorized {
		t.Fatalf("el access_token previo debio ser rechazado con 401, obtuvo %d: %s", recOldAccess.Code, recOldAccess.Body.String())
	}
	var oldAccessErr struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(recOldAccess.Body).Decode(&oldAccessErr); err != nil || oldAccessErr.Error.Code != "session_revoked" {
		t.Fatalf("esperaba error code 'session_revoked' para access_token previo, obtuvo %+v", oldAccessErr)
	}

	// 6. Una segunda sesion del mismo usuario queda cerrada (tanto su access_token como su refresh_token) -> 401
	reqSess2Access := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	reqSess2Access.Header.Set("Authorization", "Bearer "+session2.AccessToken)
	recSess2Access := httptest.NewRecorder()
	env.Router.ServeHTTP(recSess2Access, reqSess2Access)
	if recSess2Access.Code != http.StatusUnauthorized {
		t.Fatalf("el access_token de la segunda sesion debio ser rechazado con 401, obtuvo %d", recSess2Access.Code)
	}

	reqSess2Refresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqSess2Refresh.AddCookie(cookie2)
	reqSess2Refresh.Header.Set("Origin", "http://localhost:4200")
	recSess2Refresh := httptest.NewRecorder()
	env.Router.ServeHTTP(recSess2Refresh, reqSess2Refresh)
	if recSess2Refresh.Code != http.StatusUnauthorized {
		t.Fatalf("el refresh_token de la segunda sesion debio ser rechazado con 401, obtuvo %d", recSess2Refresh.Code)
	}

	// 7. El refresh_token anterior (sesion 1) es rechazado -> 401, y su uso NO revoca la familia nueva
	reqOldRefresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqOldRefresh.AddCookie(cookie1)
	reqOldRefresh.Header.Set("Origin", "http://localhost:4200")
	recOldRefresh := httptest.NewRecorder()
	env.Router.ServeHTTP(recOldRefresh, reqOldRefresh)
	if recOldRefresh.Code != http.StatusUnauthorized {
		t.Fatalf("el refresh_token previo debio ser rechazado con 401, obtuvo %d: %s", recOldRefresh.Code, recOldRefresh.Body.String())
	}

	var newFamilyRevokedCount int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM refresh_tokens WHERE family_id = $1 AND is_revoked = true",
		newFamilyID,
	).Scan(&newFamilyRevokedCount); err != nil {
		t.Fatalf("error verificando estado de familia nueva: %v", err)
	}
	if newFamilyRevokedCount != 0 {
		t.Fatalf("usar el refresh token viejo no debe revocar la familia nueva")
	}

	// 8. El refresh con la cookie nueva responde 200 OK
	reqNewRefresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	reqNewRefresh.AddCookie(newCookie)
	reqNewRefresh.Header.Set("Origin", "http://localhost:4200")
	recNewRefresh := httptest.NewRecorder()
	env.Router.ServeHTTP(recNewRefresh, reqNewRefresh)
	if recNewRefresh.Code != http.StatusOK {
		t.Fatalf("refresh con la cookie nueva debio responder 200, obtuvo %d: %s", recNewRefresh.Code, recNewRefresh.Body.String())
	}

	// 9. Intentar login con la clave inicial vieja -> Debe fallar (401); con la nueva -> 200 OK y must_change_password = false
	loginOldBody, _ := json.Marshal(map[string]string{
		"email":    user.Email,
		"password": initialPass,
	})
	reqOld := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginOldBody))
	reqOld.Header.Set("Content-Type", "application/json")
	recOld := httptest.NewRecorder()
	env.Router.ServeHTTP(recOld, reqOld)
	if recOld.Code != http.StatusUnauthorized {
		t.Fatalf("clave inicial debio quedar invalidada definitivamente, obtuvo %d", recOld.Code)
	}

	loginNewBody, _ := json.Marshal(map[string]string{
		"email":    user.Email,
		"password": newPass,
	})
	reqNew := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginNewBody))
	reqNew.Header.Set("Content-Type", "application/json")
	recNew := httptest.NewRecorder()
	env.Router.ServeHTTP(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("login con nueva clave debio ser 200, obtuvo %d", recNew.Code)
	}

	var loginRes struct {
		AccessToken string `json:"access_token"`
		User        struct {
			MustChangePassword bool `json:"must_change_password"`
		} `json:"user"`
	}
	if err := json.NewDecoder(recNew.Body).Decode(&loginRes); err != nil {
		t.Fatalf("error decodificando login con nueva clave: %v", err)
	}
	if loginRes.User.MustChangePassword {
		t.Errorf("must_change_password debio ser false tras el cambio exitoso")
	}
}

func TestAuth_ChangePassword_AtomicRollbackOnFailure(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	initialPass := "ClaveInicial2026!"
	initialHash, err := auth.HashPassword(initialPass)
	if err != nil {
		t.Fatalf("error hasheando clave inicial: %v", err)
	}

	userID := uuid.New()
	user := &domain.User{
		ID:                 userID,
		Email:              "rollback.test@madererasjt.pe",
		FullName:           "Usuario Rollback",
		PasswordHash:       initialHash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: true,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}

	_, tokenHash, err := usecases.GenerateSecureToken(32)
	if err != nil {
		t.Fatalf("error generando token: %v", err)
	}
	oldFamily := uuid.New()
	if err := env.Identity.RefreshTokenRepo.Create(env.Ctx, &domain.RefreshToken{
		FamilyID:  oldFamily,
		UserID:    userID,
		TokenHash: tokenHash,
		IsUsed:    false,
		IsRevoked: false,
		ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
	}); err != nil {
		t.Fatalf("error creando refresh token previo: %v", err)
	}

	uow := db.NewUnitOfWork(env.Pool)
	failingUC := usecases.NewChangePasswordUseCase(
		uow,
		env.Identity.UserRepo,
		env.Identity.RefreshTokenRepo,
		&failingInsertTxAuditRepo{},
		env.Config.JWTSecret,
	)

	out, err := failingUC.Execute(env.Ctx, usecases.ChangePasswordInput{
		UserID:          userID,
		CurrentPassword: initialPass,
		NewPassword:     "MiNuevaClaveSegura2026!",
		ClientIP:        "127.0.0.1",
		UserAgent:       "test-agent",
	})
	if err == nil || out != nil {
		t.Fatalf("se esperaba error al fallar auditoria transaccional y resultado nil")
	}

	// Verificar rollback completo: usuario intacto, sesion vieja intacta, sin familia nueva, sin auditoria
	persistedUser, err := env.Identity.UserRepo.GetByID(env.Ctx, userID)
	if err != nil || persistedUser == nil {
		t.Fatalf("error consultando usuario tras rollback: %v", err)
	}
	if persistedUser.PasswordHash != initialHash {
		t.Errorf("el hash de clave no debio cambiar tras rollback")
	}
	if !persistedUser.MustChangePassword {
		t.Errorf("must_change_password debio seguir en true tras rollback")
	}
	if persistedUser.TokenVersion != 1 {
		t.Errorf("token_version debio seguir en 1 tras rollback, obtuvo %d", persistedUser.TokenVersion)
	}

	var totalTokens int
	var oldTokenRevoked bool
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM refresh_tokens WHERE user_id = $1",
		userID,
	).Scan(&totalTokens); err != nil {
		t.Fatalf("error contando refresh tokens: %v", err)
	}
	if totalTokens != 1 {
		t.Errorf("esperaba exactamente 1 refresh token tras rollback, obtuvo %d", totalTokens)
	}
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT is_revoked FROM refresh_tokens WHERE token_hash = $1",
		tokenHash,
	).Scan(&oldTokenRevoked); err != nil {
		t.Fatalf("error consultando refresh token previo: %v", err)
	}
	if oldTokenRevoked {
		t.Errorf("el refresh token previo no debio quedar revocado tras rollback")
	}

	var auditCount int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM audit_log WHERE action = 'auth.password_changed' AND entity_id = $1",
		userID.String(),
	).Scan(&auditCount); err != nil {
		t.Fatalf("error consultando audit_log tras rollback: %v", err)
	}
	if auditCount != 0 {
		t.Errorf("no debio quedar registro en audit_log tras rollback, obtuvo %d", auditCount)
	}
}

func TestAuth_ChangePassword_ConcurrentRequests_OnlyOneSucceeds(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes activas: %v", err)
	}

	initialPass := "ClaveInicial2026!"
	initialHash, err := auth.HashPassword(initialPass)
	if err != nil {
		t.Fatalf("error hasheando clave inicial: %v", err)
	}

	userID := uuid.New()
	user := &domain.User{
		ID:                 userID,
		Email:              "concurrente.clave@madererasjt.pe",
		FullName:           "Usuario Concurrente",
		PasswordHash:       initialHash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: true,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}
	if err := env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{warehouses[0].ID}); err != nil {
		t.Fatalf("error asignando sede: %v", err)
	}

	login := func() string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"email": user.Email, "password": initialPass})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("login inicial fallo: %d %s", rec.Code, rec.Body.String())
		}
		var res struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.AccessToken == "" {
			t.Fatalf("respuesta de login invalida: %v %s", err, rec.Body.String())
		}
		return res.AccessToken
	}

	tokens := []string{login(), login()}
	newPasswords := []string{"PrimeraNueva2026!", "SegundaNueva2026!"}
	statuses := make([]int, 2)
	bodies := make([]string, 2)

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			body, _ := json.Marshal(map[string]string{
				"current_password": initialPass,
				"new_password":     newPasswords[idx],
			})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+tokens[idx])
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			env.Router.ServeHTTP(rec, req)
			statuses[idx] = rec.Code
			bodies[idx] = rec.Body.String()
		}(i)
	}
	close(start)
	wg.Wait()

	successes := 0
	winner := -1
	for i, status := range statuses {
		switch status {
		case http.StatusOK:
			successes++
			winner = i
		case http.StatusBadRequest, http.StatusUnauthorized:
		default:
			t.Fatalf("estado inesperado en cambio concurrente %d: %d %s", i, status, bodies[i])
		}
	}
	if successes != 1 {
		t.Fatalf("esperaba exactamente un cambio exitoso, obtuve %d: %v %v", successes, statuses, bodies)
	}

	persisted, err := env.Identity.UserRepo.GetByID(env.Ctx, userID)
	if err != nil || persisted == nil {
		t.Fatalf("error consultando usuario tras cambios concurrentes: %v", err)
	}
	if persisted.TokenVersion != 2 {
		t.Fatalf("esperaba token_version=2 tras un solo cambio exitoso, obtuvo %d", persisted.TokenVersion)
	}

	currentMatch, err := auth.VerifyPassword(persisted.PasswordHash, newPasswords[winner])
	if err != nil || !currentMatch {
		t.Fatalf("el hash final debe corresponder a la contraseña del cambio ganador")
	}
	staleMatch, err := auth.VerifyPassword(persisted.PasswordHash, newPasswords[1-winner])
	if err == nil && staleMatch {
		t.Fatalf("el cambio perdedor no debe sobrescribir al ganador")
	}

	var auditCount int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM audit_log WHERE action = 'auth.password_changed' AND entity_id = $1",
		userID.String(),
	).Scan(&auditCount); err != nil {
		t.Fatalf("error contando auditoria: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("esperaba una sola auditoria de cambio de clave, obtuvo %d", auditCount)
	}

	var activeTokens int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM refresh_tokens WHERE user_id = $1 AND is_revoked = false",
		userID,
	).Scan(&activeTokens); err != nil {
		t.Fatalf("error contando tokens activos: %v", err)
	}
	if activeTokens != 1 {
		t.Fatalf("esperaba exactamente una familia activa tras el cambio, obtuvo %d", activeTokens)
	}

	var winnerToken struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal([]byte(bodies[winner]), &winnerToken); err != nil || winnerToken.AccessToken == "" {
		t.Fatalf("el cambio ganador debio devolver access_token: %v %s", err, bodies[winner])
	}
	reqProtected := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouses[0].ID), nil)
	reqProtected.Header.Set("Authorization", "Bearer "+winnerToken.AccessToken)
	recProtected := httptest.NewRecorder()
	env.Router.ServeHTTP(recProtected, reqProtected)
	if recProtected.Code != http.StatusOK {
		t.Fatalf("la sesion del cambio ganador debio operar de inmediato, obtuvo %d: %s", recProtected.Code, recProtected.Body.String())
	}
}
