package identity_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestAuth_MustChangePassword_EnforcementAndPolicy(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, _ := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	warehouseID := warehouses[0].ID

	initialPass := "ClaveInicial2026!"
	initialHash, _ := auth.HashPassword(initialPass)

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
	_ = env.Identity.UserRepo.Create(env.Ctx, user)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{warehouseID})

	token, _ := auth.GenerateAccessToken(user.ID, user.Email, user.RoleID, user.TokenVersion, env.Config.JWTSecret, 15*time.Minute)

	// 1. Intento de acceder a un recurso protegido con must_change_password = true -> 403 password_change_required
	reqProtected := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	reqProtected.Header.Set("Authorization", "Bearer "+token)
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
	_ = json.NewDecoder(recProtected.Body).Decode(&errPayload)
	if errPayload.Error.Code != "password_change_required" {
		t.Errorf("esperaba code 'password_change_required', obtuvo '%s'", errPayload.Error.Code)
	}

	// 2. Intento de cambio con contraseña que incumple la política mínima (<8 chars o sin números) -> 400
	weakBody, _ := json.Marshal(map[string]string{
		"current_password": initialPass,
		"new_password":     "corta1",
	})
	reqWeak := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(weakBody))
	reqWeak.Header.Set("Authorization", "Bearer "+token)
	reqWeak.Header.Set("Content-Type", "application/json")
	recWeak := httptest.NewRecorder()
	env.Router.ServeHTTP(recWeak, reqWeak)

	if recWeak.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400 para clave que viola politica minima, obtuvo %d: %s", recWeak.Code, recWeak.Body.String())
	}

	// 3. Cambio exitoso con clave robusta (cumple politica) -> 200 OK
	newPass := "MiNuevaClaveSegura2026!"
	validBody, _ := json.Marshal(map[string]string{
		"current_password": initialPass,
		"new_password":     newPass,
	})
	reqValid := httptest.NewRequest(http.MethodPost, "/api/v1/auth/change-password", bytes.NewReader(validBody))
	reqValid.Header.Set("Authorization", "Bearer "+token)
	reqValid.Header.Set("Content-Type", "application/json")
	recValid := httptest.NewRecorder()
	env.Router.ServeHTTP(recValid, reqValid)

	if recValid.Code != http.StatusOK {
		t.Fatalf("esperaba 200 al cambiar contrasena correctamente, obtuvo %d: %s", recValid.Code, recValid.Body.String())
	}

	// 4. Intentar login con la clave inicial vieja -> Debe fallar (invalidada para siempre)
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

	// 5. Login con la nueva clave -> Exito, y now must_change_password es false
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
	_ = json.NewDecoder(recNew.Body).Decode(&loginRes)
	if loginRes.User.MustChangePassword {
		t.Errorf("must_change_password debio ser false tras el cambio exitoso")
	}

	// 6. Con el nuevo token, el recurso protegido ahora responde 200 OK
	reqAfter := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	reqAfter.Header.Set("Authorization", "Bearer "+loginRes.AccessToken)
	recAfter := httptest.NewRecorder()
	env.Router.ServeHTTP(recAfter, reqAfter)

	if recAfter.Code != http.StatusOK {
		t.Errorf("esperaba 200 tras cambio de clave, obtuvo %d: %s", recAfter.Code, recAfter.Body.String())
	}
}
