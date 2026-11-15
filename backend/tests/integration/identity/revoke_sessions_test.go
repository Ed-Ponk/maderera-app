package identity_test

import (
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

func TestAuth_RevokeAllSessions_TokenVersion(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, _ := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	warehouseID := warehouses[0].ID

	userID := uuid.New()
	hash, _ := auth.HashPassword("ClaveSegura2026!")
	user := &domain.User{
		ID:                 userID,
		Email:              "sesion.multiple@madererasjt.pe",
		FullName:           "Usuario Dispositivos",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, userID, []uuid.UUID{warehouseID})

	// Token de sesion A emitido con token_version = 1
	tokenA, _ := auth.GenerateAccessToken(user.ID, user.Email, user.RoleID, 1, env.Config.JWTSecret, 15*time.Minute)

	// Usuario ejecuta "cerrar sesión en todos los dispositivos"
	revokeReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/revoke-sessions", nil)
	revokeReq.Header.Set("Authorization", "Bearer "+tokenA)
	revokeRec := httptest.NewRecorder()
	env.Router.ServeHTTP(revokeRec, revokeReq)

	if revokeRec.Code != http.StatusOK {
		t.Fatalf("esperaba 200 al revocar sesiones, obtuvo %d: %s", revokeRec.Code, revokeRec.Body.String())
	}

	// Token A (antiguo token_version = 1) debe ser rechazado inmediatamente con 401 (session_revoked)
	reqCheck := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", warehouseID), nil)
	reqCheck.Header.Set("Authorization", "Bearer "+tokenA)
	recCheck := httptest.NewRecorder()
	env.Router.ServeHTTP(recCheck, reqCheck)

	if recCheck.Code != http.StatusUnauthorized {
		t.Fatalf("esperaba 401 tras revocar todas las sesiones, obtuvo %d: %s", recCheck.Code, recCheck.Body.String())
	}

	var errPayload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.NewDecoder(recCheck.Body).Decode(&errPayload)
	if errPayload.Error.Code != "session_revoked" {
		t.Errorf("esperaba code 'session_revoked', obtuvo '%s'", errPayload.Error.Code)
	}
}
