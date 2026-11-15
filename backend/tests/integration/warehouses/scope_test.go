package warehouses_test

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

func TestScope_WarehouseIsolation_ForbiddenAcrossWarehouses(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Obtener las sedes sembradas (Paita y Talara)
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) < 2 {
		t.Fatalf("error obteniendo sedes sembradas: %v", err)
	}

	var paitaID, talaraID uuid.UUID
	for _, w := range warehouses {
		if w.Code == "PAITA" {
			paitaID = w.ID
		} else if w.Code == "TALARA" {
			talaraID = w.ID
		}
	}
	if paitaID == uuid.Nil || talaraID == uuid.Nil {
		t.Fatalf("no se encontraron sedes PAITA o TALARA en la base de datos")
	}

	// 2. Crear usuario Encargado asignado EXCLUSIVAMENTE a Talara
	talaraKeeperPass := "KeeperTalara2026!"
	hash, err := auth.HashPassword(talaraKeeperPass)
	if err != nil {
		t.Fatalf("error hasheando clave: %v", err)
	}

	talaraKeeperID := uuid.New()
	talaraKeeper := &domain.User{
		ID:                 talaraKeeperID,
		Email:              "encargado.talara@madererasjt.pe",
		FullName:           "Encargado Talara",
		PasswordHash:       hash,
		RoleID:             "encargado_almacen",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, talaraKeeper); err != nil {
		t.Fatalf("error creando usuario encargado: %v", err)
	}
	// Asignar solo a Talara
	if err := env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, talaraKeeperID, []uuid.UUID{talaraID}); err != nil {
		t.Fatalf("error asignando sede talara: %v", err)
	}

	// 3. Crear usuario Dueño con alcance global
	ownerID := uuid.New()
	ownerHash, _ := auth.HashPassword("DuenoClave2026!")
	owner := &domain.User{
		ID:                 ownerID,
		Email:              "dueno.global@madererasjt.pe",
		FullName:           "Dueño General",
		PasswordHash:       ownerHash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, owner); err != nil {
		t.Fatalf("error creando dueno: %v", err)
	}

	// 4. Iniciar sesión como Encargado de Talara
	loginBody, _ := json.Marshal(map[string]string{
		"email":    talaraKeeper.Email,
		"password": talaraKeeperPass,
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	env.Router.ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusOK {
		t.Fatalf("login encargado fallo con codigo %d: %s", loginRec.Code, loginRec.Body.String())
	}
	var loginRes struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(loginRec.Body).Decode(&loginRes)
	talaraKeeperToken := loginRes.AccessToken

	// 5. Encargado de Talara intenta consultar sede TALARA -> 200 OK
	reqTalara := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", talaraID), nil)
	reqTalara.Header.Set("Authorization", "Bearer "+talaraKeeperToken)
	recTalara := httptest.NewRecorder()
	env.Router.ServeHTTP(recTalara, reqTalara)

	if recTalara.Code != http.StatusOK {
		t.Errorf("esperaba 200 consultando su propia sede (Talara), obtuvo %d: %s", recTalara.Code, recTalara.Body.String())
	}

	// 6. Encargado de Talara intenta consultar sede PAITA -> 403 Forbidden (warehouse_out_of_scope)
	reqPaita := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", paitaID), nil)
	reqPaita.Header.Set("Authorization", "Bearer "+talaraKeeperToken)
	recPaita := httptest.NewRecorder()
	env.Router.ServeHTTP(recPaita, reqPaita)

	if recPaita.Code != http.StatusForbidden {
		t.Fatalf("esperaba 403 Forbidden consultando Paita desde Talara, obtuvo %d: %s", recPaita.Code, recPaita.Body.String())
	}

	var errPayload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.NewDecoder(recPaita.Body).Decode(&errPayload)
	if errPayload.Error.Code != "warehouse_out_of_scope" {
		t.Errorf("esperaba error code 'warehouse_out_of_scope', obtuvo '%s'", errPayload.Error.Code)
	}

	// 7. Dueño consulta PAITA -> 200 OK (Alcance global)
	ownerToken, _ := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, owner.TokenVersion, env.Config.JWTSecret, 15*time.Minute)
	reqOwner := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/warehouses/%s", paitaID), nil)
	reqOwner.Header.Set("Authorization", "Bearer "+ownerToken)
	recOwner := httptest.NewRecorder()
	env.Router.ServeHTTP(recOwner, reqOwner)

	if recOwner.Code != http.StatusOK {
		t.Errorf("esperaba 200 para Dueno en Paita, obtuvo %d: %s", recOwner.Code, recOwner.Body.String())
	}
}
