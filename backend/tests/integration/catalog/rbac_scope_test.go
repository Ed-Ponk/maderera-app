package catalog_test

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

func TestCatalog_RBAC_RoleVisibilityAndWarehouseScoping(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Identificar sedes Paita, Chiclayo y Talara
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) < 3 {
		t.Fatalf("error obteniendo sedes sembradas: %v", err)
	}

	var paitaID, chiclayoID, talaraID uuid.UUID
	for _, w := range warehouses {
		switch w.Code {
		case "PAITA":
			paitaID = w.ID
		case "CHICLAYO":
			chiclayoID = w.ID
		case "TALARA":
			talaraID = w.ID
		}
	}

	// 2. Crear usuarios para cada rol
	pass := "SecurityTest2026!"
	hash, _ := auth.HashPassword(pass)

	// Dueño
	ownerID := uuid.New()
	owner := &domain.User{
		ID:                 ownerID,
		Email:              "owner.rbac@madererasjt.pe",
		FullName:           "Dueño RBAC",
		PasswordHash:       hash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, owner)
	ownerToken, _ := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, owner.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// Ventas asignado a Chiclayo
	salesID := uuid.New()
	salesChiclayo := &domain.User{
		ID:                 salesID,
		Email:              "ventas.chiclayo@madererasjt.pe",
		FullName:           "Ventas Chiclayo",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, salesChiclayo)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, salesID, []uuid.UUID{chiclayoID})
	salesToken, _ := auth.GenerateAccessToken(salesChiclayo.ID, salesChiclayo.Email, salesChiclayo.RoleID, salesChiclayo.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// Encargado de almacén asignado a Talara
	keeperID := uuid.New()
	keeperTalara := &domain.User{
		ID:                 keeperID,
		Email:              "encargado.talara@madererasjt.pe",
		FullName:           "Encargado Talara",
		PasswordHash:       hash,
		RoleID:             "encargado_almacen",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, keeperTalara)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, keeperID, []uuid.UUID{talaraID})
	keeperToken, _ := auth.GenerateAccessToken(keeperTalara.ID, keeperTalara.Email, keeperTalara.RoleID, keeperTalara.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// 3. Crear una variante de Tablón
	products, _ := env.Catalog.Repo.ListProducts(env.Ctx, "tablon")
	prodID := products[0].ID

	vPayload := map[string]any{
		"product_id": prodID,
		"sku":        "TABLON-RBAC-01",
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
		t.Fatalf("error creando variante: %s", recV.Body.String())
	}

	var createdVar struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recV.Body.Bytes(), &createdVar)
	variantID := createdVar.ID

	// 4. Fijar precios en Paita (S/ 8.50) y Chiclayo (S/ 8.75)
	paitaPricePayload := map[string]string{"warehouse_id": paitaID.String(), "price": "8.5000"}
	pBody1, _ := json.Marshal(paitaPricePayload)
	reqP1 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBody1))
	reqP1.Header.Set("Authorization", "Bearer "+ownerToken)
	reqP1.Header.Set("Content-Type", "application/json")
	recP1 := httptest.NewRecorder()
	env.Router.ServeHTTP(recP1, reqP1)
	if recP1.Code != http.StatusOK {
		t.Fatalf("error fijando precio Paita: %s", recP1.Body.String())
	}

	chiclayoPricePayload := map[string]string{"warehouse_id": chiclayoID.String(), "price": "8.7500"}
	pBody2, _ := json.Marshal(chiclayoPricePayload)
	reqP2 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBody2))
	reqP2.Header.Set("Authorization", "Bearer "+ownerToken)
	reqP2.Header.Set("Content-Type", "application/json")
	recP2 := httptest.NewRecorder()
	env.Router.ServeHTTP(recP2, reqP2)
	if recP2.Code != http.StatusOK {
		t.Fatalf("error fijando precio Chiclayo: %s", recP2.Body.String())
	}

	// 5. Verificación 1: Dueño consulta variantes -> Recibe precios de ambas sedes
	reqOwner := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/variants", nil)
	reqOwner.Header.Set("Authorization", "Bearer "+ownerToken)
	recOwner := httptest.NewRecorder()
	env.Router.ServeHTTP(recOwner, reqOwner)
	if recOwner.Code != http.StatusOK {
		t.Fatalf("error consultando variantes como dueño: %d", recOwner.Code)
	}

	var ownerVariants []struct {
		ID     string `json:"id"`
		Prices []struct {
			WarehouseCode string `json:"warehouse_code"`
			Price         string `json:"price"`
		} `json:"prices"`
	}
	_ = json.Unmarshal(recOwner.Body.Bytes(), &ownerVariants)
	if len(ownerVariants) == 0 || len(ownerVariants[0].Prices) != 2 {
		t.Errorf("Dueño debe ver precios de todas las sedes (esperados 2, obtenidos: %d)", len(ownerVariants[0].Prices))
	}

	// 6. Verificación 2: Ventas de Chiclayo consulta variantes -> Solo ve precio de Chiclayo
	reqSales := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/variants", nil)
	reqSales.Header.Set("Authorization", "Bearer "+salesToken)
	recSales := httptest.NewRecorder()
	env.Router.ServeHTTP(recSales, reqSales)
	if recSales.Code != http.StatusOK {
		t.Fatalf("error consultando variantes como ventas: %d", recSales.Code)
	}

	var salesVariants []struct {
		ID     string `json:"id"`
		Prices []struct {
			WarehouseCode string `json:"warehouse_code"`
			Price         string `json:"price"`
		} `json:"prices"`
	}
	_ = json.Unmarshal(recSales.Body.Bytes(), &salesVariants)
	if len(salesVariants) == 0 || len(salesVariants[0].Prices) != 1 {
		t.Fatalf("Ventas de Chiclayo debe ver ÚNICAMENTE precios de su sede (obtenidos: %d)", len(salesVariants[0].Prices))
	}
	if salesVariants[0].Prices[0].WarehouseCode != "CHICLAYO" {
		t.Errorf("Ventas de Chiclayo no debe ver precios de otras sedes (obtenido: %s)", salesVariants[0].Prices[0].WarehouseCode)
	}

	// 7. Verificación 3: Ventas intenta escribir o actualizar precios -> 403 Forbidden
	reqSalesWrite := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBody2))
	reqSalesWrite.Header.Set("Authorization", "Bearer "+salesToken)
	reqSalesWrite.Header.Set("Content-Type", "application/json")
	recSalesWrite := httptest.NewRecorder()
	env.Router.ServeHTTP(recSalesWrite, reqSalesWrite)
	if recSalesWrite.Code != http.StatusForbidden {
		t.Errorf("Ventas NO puede actualizar precios. Esperado 403 Forbidden, obtenido %d", recSalesWrite.Code)
	}

	// 8. Verificación 4: Encargado de almacén en patio -> Arreglo prices estrictamente vacío
	reqKeeper := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/variants", nil)
	reqKeeper.Header.Set("Authorization", "Bearer "+keeperToken)
	recKeeper := httptest.NewRecorder()
	env.Router.ServeHTTP(recKeeper, reqKeeper)
	if recKeeper.Code != http.StatusOK {
		t.Fatalf("error consultando variantes como encargado: %d", recKeeper.Code)
	}

	var keeperVariants []struct {
		ID     string `json:"id"`
		Prices []struct {
			WarehouseCode string `json:"warehouse_code"`
		} `json:"prices"`
	}
	_ = json.Unmarshal(recKeeper.Body.Bytes(), &keeperVariants)
	if len(keeperVariants) == 0 {
		t.Fatalf("Encargado debe poder consultar variantes físicas del catálogo")
	}
	if len(keeperVariants[0].Prices) != 0 {
		t.Errorf("Encargado de almacén no debe ver precios. Esperado array vacío [], obtenidos: %d precios", len(keeperVariants[0].Prices))
	}

	// 9. Verificación 5: Ausencia total de campos de costo en toda la respuesta JSON
	rawSalesJSON := recSales.Body.String()
	rawKeeperJSON := recKeeper.Body.String()
	if bytes.Contains([]byte(rawSalesJSON), []byte("cost")) || bytes.Contains([]byte(rawSalesJSON), []byte("unit_cost")) {
		t.Errorf("RESPUESTA DE VENTAS EXPONE CAMPOS DE COSTO: %s", rawSalesJSON)
	}
	if bytes.Contains([]byte(rawKeeperJSON), []byte("cost")) || bytes.Contains([]byte(rawKeeperJSON), []byte("unit_cost")) {
		t.Errorf("RESPUESTA DE ENCARGADO EXPONE CAMPOS DE COSTO: %s", rawKeeperJSON)
	}
}
