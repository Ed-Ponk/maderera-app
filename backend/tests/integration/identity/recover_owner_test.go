package identity_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestOwner_RecoverOwnerCLI(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	ownerEmail := "dueno.olvidado@madererasjt.pe"
	oldHash, _ := auth.HashPassword("ClaveViejaOlvidada123!")

	ownerID := uuid.New()
	owner := &domain.User{
		ID:                 ownerID,
		Email:              ownerEmail,
		FullName:           "Dueño de la Maderera",
		PasswordHash:       oldHash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, owner)

	// Token emitido antes de la recuperación
	oldToken, _ := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, 1, env.Config.JWTSecret, 15*time.Minute)

	// Ejecución del caso de uso de recuperación (mismo que invoca --recover-owner)
	tempPassword, err := env.Identity.RecoverOwnerUC.Execute(env.Ctx, ownerEmail)
	if err != nil {
		t.Fatalf("error ejecutando recuperacion de dueno: %v", err)
	}

	if len(tempPassword) != 10 {
		t.Errorf("clave temporal debio tener 10 caracteres, tiene %d", len(tempPassword))
	}

	// Login con la clave temporal generada
	loginBody, _ := json.Marshal(map[string]string{
		"email":    ownerEmail,
		"password": tempPassword,
	})
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	reqLogin.Header.Set("Content-Type", "application/json")
	recLogin := httptest.NewRecorder()
	env.Router.ServeHTTP(recLogin, reqLogin)

	if recLogin.Code != http.StatusOK {
		t.Fatalf("login con clave temporal debio ser exitoso, obtuvo %d: %s", recLogin.Code, recLogin.Body.String())
	}

	var loginRes struct {
		User struct {
			MustChangePassword bool `json:"must_change_password"`
		} `json:"user"`
	}
	_ = json.NewDecoder(recLogin.Body).Decode(&loginRes)
	if !loginRes.User.MustChangePassword {
		t.Errorf("login con clave temporal de recuperacion debe exigir must_change_password=true")
	}

	// Token anterior debe estar invalidado
	warehouses, _ := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	reqOldToken := httptest.NewRequest(http.MethodGet, "/api/v1/warehouses/"+warehouses[0].ID.String(), nil)
	reqOldToken.Header.Set("Authorization", "Bearer "+oldToken)
	recOldToken := httptest.NewRecorder()
	env.Router.ServeHTTP(recOldToken, reqOldToken)

	if recOldToken.Code != http.StatusUnauthorized {
		t.Errorf("token anterior debio ser rechazado con 401 tras la recuperacion, obtuvo %d", recOldToken.Code)
	}
}
