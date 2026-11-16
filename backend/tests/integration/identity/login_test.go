package identity_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestAuth_Login_SuccessAndTimingParity(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	realEmail := "operador@madererasjt.pe"
	realPassword := "ClaveValida2026!"
	hash, err := auth.HashPassword(realPassword)
	if err != nil {
		t.Fatalf("error hasheando password: %v", err)
	}

	user := &domain.User{
		ID:                 uuid.New(),
		Email:              realEmail,
		FullName:           "Operador Patio",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}

	// 1. Login exitoso -> 200 OK con access token y cookie HttpOnly
	loginBody, _ := json.Marshal(map[string]string{
		"email":    realEmail,
		"password": realPassword,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.Router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 en login exitoso, obtuvo %d: %s", rec.Code, rec.Body.String())
	}

	cookies := rec.Result().Cookies()
	var hasRefreshCookie bool
	for _, c := range cookies {
		if c.Name == "refresh_token" && c.HttpOnly && c.Value != "" {
			hasRefreshCookie = true
			break
		}
	}
	if !hasRefreshCookie {
		t.Errorf("no se encontro cookie refresh_token HttpOnly en respuesta de login")
	}

	// 2. Login con clave incorrecta para usuario existente -> 401 unauthenticated
	badPassBody, _ := json.Marshal(map[string]string{
		"email":    realEmail,
		"password": "PasswordEquivocado999!",
	})
	reqBadPass := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badPassBody))
	reqBadPass.Header.Set("Content-Type", "application/json")
	recBadPass := httptest.NewRecorder()
	env.Router.ServeHTTP(recBadPass, reqBadPass)

	if recBadPass.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 para clave incorrecta, obtuvo %d: %s", recBadPass.Code, recBadPass.Body.String())
	}

	// 3. Login con correo inexistente -> 401 unauthenticated
	noUserBody, _ := json.Marshal(map[string]string{
		"email":    "noexiste_totalmente@madererasjt.pe",
		"password": "PasswordCualquiera999!",
	})
	reqNoUser := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(noUserBody))
	reqNoUser.Header.Set("Content-Type", "application/json")
	recNoUser := httptest.NewRecorder()
	env.Router.ServeHTTP(recNoUser, reqNoUser)

	if recNoUser.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 para correo inexistente, obtuvo %d: %s", recNoUser.Code, recNoUser.Body.String())
	}

	// 4. Verificar paridad exacta de respuesta entre clave incorrecta y usuario inexistente (Adjustment 4)
	var errBadPass, errNoUser struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(recBadPass.Body).Decode(&errBadPass)
	_ = json.NewDecoder(recNoUser.Body).Decode(&errNoUser)

	if errBadPass.Error.Code != "unauthenticated" || errNoUser.Error.Code != "unauthenticated" {
		t.Errorf("ambos codigos deben ser 'unauthenticated', obtuvo badPass=%s, noUser=%s", errBadPass.Error.Code, errNoUser.Error.Code)
	}
	if errBadPass.Error.Message != errNoUser.Error.Message {
		t.Errorf("los mensajes deben ser identicos para evitar enumeracion de usuarios")
	}
}

func TestAuth_Login_InactiveUser_ReturnsGenericUnauthenticated(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	inactiveEmail := "inactivo@madererasjt.pe"
	inactivePassword := "ClaveInactivo2026!"
	hash, _ := auth.HashPassword(inactivePassword)

	inactiveUser := &domain.User{
		ID:                 uuid.New(),
		Email:              inactiveEmail,
		FullName:           "Usuario Inactivo",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           false, // Usuario desactivado
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, inactiveUser); err != nil {
		t.Fatalf("error creando usuario inactivo: %v", err)
	}

	loginBody, _ := json.Marshal(map[string]string{
		"email":    inactiveEmail,
		"password": inactivePassword,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.Router.ServeHTTP(rec, req)

	// Debe responder 401 Unauthorized con respuesta genérica idéntica a credenciales inválidas
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 Unauthorized para usuario inactivo, obtuvo %d: %s", rec.Code, rec.Body.String())
	}

	var errPayload struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&errPayload)

	if errPayload.Error.Code != "unauthenticated" {
		t.Errorf("esperaba code 'unauthenticated' para usuario inactivo, obtuvo '%s'", errPayload.Error.Code)
	}
	if errPayload.Error.Message != "Credenciales incorrectas o sesión no iniciada." {
		t.Errorf("esperaba mensaje generico identico, obtuvo '%s'", errPayload.Error.Message)
	}

	// Verificar que en audit_log sí se registró el motivo exacto para los administradores
	var auditCount int
	err := env.Pool.QueryRow(env.Ctx,
		"SELECT count(*) FROM audit_log WHERE action = 'auth.login_failed' AND (new_data->>'reason') = 'user_inactive'",
	).Scan(&auditCount)
	if err != nil || auditCount == 0 {
		t.Errorf("debio registrarse la auditoria interna con motivo user_inactive, count: %d, err: %v", auditCount, err)
	}
}
