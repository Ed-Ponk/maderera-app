package catalog_test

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

func TestCatalog_EnumOptions_RenameBlockedWhenOptionInUse(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Crear Dueño autenticado
	ownerPass := "OwnerEnum2026!"
	hash, _ := auth.HashPassword(ownerPass)
	ownerID := uuid.New()
	owner := &domain.User{
		ID:                 ownerID,
		Email:              "owner.enum@madererasjt.pe",
		FullName:           "Dueño Enum",
		PasswordHash:       hash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, owner)
	ownerToken, _ := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, owner.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// 2. Obtener producto PROD-TABLON y crear variante usando calidad="comercial"
	products, err := env.Catalog.Repo.ListProducts(env.Ctx, "tablon")
	if err != nil || len(products) == 0 {
		t.Fatalf("no se encontró producto base tablon: %v", err)
	}
	prodID := products[0].ID

	vPayload := map[string]any{
		"product_id": prodID,
		"sku":        "TABLON-ENUM-TEST-01",
		"attributes": map[string]any{
			"especie": "tornillo",
			"calidad": "comercial",
			"espesor": "2",
			"ancho":   "8",
			"largo":   "10",
		},
	}
	vBody, _ := json.Marshal(vPayload)
	reqV := httptest.NewRequest(http.MethodPost, "/api/v1/catalog/variants", bytes.NewReader(vBody))
	reqV.Header.Set("Authorization", "Bearer "+ownerToken)
	reqV.Header.Set("Content-Type", "application/json")
	recV := httptest.NewRecorder()
	env.Router.ServeHTTP(recV, reqV)
	if recV.Code != http.StatusCreated {
		t.Fatalf("error creando variante de prueba: %s", recV.Body.String())
	}

	// 3. Intentar renombrar la opción "comercial" a "estándar"
	// Enviamos solo ["selecta", "estandar"], lo que omite "comercial"
	updateAttrPayload := map[string]any{
		"name":         "Calidad Modificada",
		"options":      []string{"selecta", "estandar"},
		"is_required":  true,
		"display_order": 2,
	}
	uBody, _ := json.Marshal(updateAttrPayload)
	reqU := httptest.NewRequest(http.MethodPut, "/api/v1/catalog/types/tablon/attributes/calidad", bytes.NewReader(uBody))
	reqU.Header.Set("Authorization", "Bearer "+ownerToken)
	reqU.Header.Set("Content-Type", "application/json")
	recU := httptest.NewRecorder()
	env.Router.ServeHTTP(recU, reqU)

	// Debe fallar con 409 Conflict y código enum_option_in_use
	if recU.Code != http.StatusConflict {
		t.Fatalf("se esperaba 409 Conflict al renombrar/eliminar opción en uso, obtenido: %d (body: %s)", recU.Code, recU.Body.String())
	}

	var errResp struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(recU.Body.Bytes(), &errResp)
	if errResp.Error.Code != "enum_option_in_use" {
		t.Errorf("código de error esperado 'enum_option_in_use', obtenido '%s'", errResp.Error.Code)
	}

	// 4. Agregar nueva opción retrocompatible ("extra"): debe tener éxito
	addAttrPayload := map[string]any{
		"name":         "Calidad",
		"options":      []string{"comercial", "selecta", "extra"},
		"is_required":  true,
		"display_order": 2,
	}
	aBody, _ := json.Marshal(addAttrPayload)
	reqA := httptest.NewRequest(http.MethodPut, "/api/v1/catalog/types/tablon/attributes/calidad", bytes.NewReader(aBody))
	reqA.Header.Set("Authorization", "Bearer "+ownerToken)
	reqA.Header.Set("Content-Type", "application/json")
	recA := httptest.NewRecorder()
	env.Router.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK {
		t.Fatalf("esperado 200 al agregar nueva opción de enum, obtenido: %d (body: %s)", recA.Code, recA.Body.String())
	}
}
