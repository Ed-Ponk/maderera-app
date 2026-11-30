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

	// 7. Verificación 3: Ventas y Encargado de almacén intentan escribir en catálogo -> 403 Forbidden
	writeChecks := []struct {
		method string
		path   string
		body   []byte
	}{
		{http.MethodPost, "/api/v1/catalog/products", []byte(`{"product_type_id":"tablon","code":"P-FORB","name":"Prohibido"}`)},
		{http.MethodPost, "/api/v1/catalog/variants", vBody},
		{http.MethodPut, fmt.Sprintf("/api/v1/catalog/variants/%s", variantID), []byte(`{"attributes":{"especie":"tornillo"}}`)},
		{http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), pBody2},
		{http.MethodPut, "/api/v1/catalog/types/tablon/attributes/calidad", []byte(`{"name":"Calidad","options":["comercial"],"is_required":true,"display_order":1}`)},
	}
	for _, tc := range writeChecks {
		for _, actor := range []struct {
			name  string
			token string
		}{
			{"ventas", salesToken},
			{"encargado_almacen", keeperToken},
		} {
			reqForb := httptest.NewRequest(tc.method, tc.path, bytes.NewReader(tc.body))
			reqForb.Header.Set("Authorization", "Bearer "+actor.token)
			reqForb.Header.Set("Content-Type", "application/json")
			recForb := httptest.NewRecorder()
			env.Router.ServeHTTP(recForb, reqForb)
			if recForb.Code != http.StatusForbidden {
				t.Errorf("%s NO puede escribir en %s %s. Esperado 403 Forbidden, obtenido %d (%s)",
					actor.name, tc.method, tc.path, recForb.Code, recForb.Body.String())
			}
		}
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

func TestCatalog_RBAC_AdministrativeCannotSetPriceOutOfScope_AndTalaraUserDoesNotReadPaitaPrices(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Obtener sedes Paita y Talara
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes: %v", err)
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
		t.Fatalf("se requieren sedes PAITA y TALARA para la prueba")
	}

	// 2. Crear Dueño para configuración inicial
	ownerPass := "OwnerIso2026!"
	hashO, _ := auth.HashPassword(ownerPass)
	ownerID := uuid.New()
	owner := &domain.User{
		ID:                 ownerID,
		Email:              "owner.iso@madererasjt.pe",
		FullName:           "Dueño Aislamiento",
		PasswordHash:       hashO,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, owner)
	ownerToken, _ := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, owner.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// 3. Crear variante de Tablón
	products, err := env.Catalog.Repo.ListProducts(env.Ctx, "tablon")
	if err != nil || len(products) == 0 {
		t.Fatalf("no se encontró producto base: %v", err)
	}

	varPayload := map[string]any{
		"product_id": products[0].ID,
		"sku":        "TABLON-ISO-2X6X10",
		"attributes": map[string]any{
			"especie": "tornillo",
			"calidad": "comercial",
			"espesor": "2",
			"ancho":   "6",
			"largo":   "10",
		},
	}
	vBody, _ := json.Marshal(varPayload)
	reqVar := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/products/%s/variants", products[0].ID), bytes.NewReader(vBody))
	reqVar.Header.Set("Authorization", "Bearer "+ownerToken)
	reqVar.Header.Set("Content-Type", "application/json")
	recVar := httptest.NewRecorder()
	env.Router.ServeHTTP(recVar, reqVar)
	if recVar.Code != http.StatusCreated {
		t.Fatalf("error creando variante: %d (%s)", recVar.Code, recVar.Body.String())
	}

	var createdVar struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recVar.Body.Bytes(), &createdVar)
	variantID, _ := uuid.Parse(createdVar.ID)

	// 4. Dueño fija precios vigentes en Paita (S/ 8.50) y Talara (S/ 9.50)
	pBodyPaita, _ := json.Marshal(map[string]string{"warehouse_id": paitaID.String(), "price": "8.5000"})
	reqP1 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBodyPaita))
	reqP1.Header.Set("Authorization", "Bearer "+ownerToken)
	reqP1.Header.Set("Content-Type", "application/json")
	recP1 := httptest.NewRecorder()
	env.Router.ServeHTTP(recP1, reqP1)
	if recP1.Code != http.StatusOK {
		t.Fatalf("error fijando precio Paita: %d", recP1.Code)
	}

	pBodyTalara, _ := json.Marshal(map[string]string{"warehouse_id": talaraID.String(), "price": "9.5000"})
	reqP2 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBodyTalara))
	reqP2.Header.Set("Authorization", "Bearer "+ownerToken)
	reqP2.Header.Set("Content-Type", "application/json")
	recP2 := httptest.NewRecorder()
	env.Router.ServeHTTP(recP2, reqP2)
	if recP2.Code != http.StatusOK {
		t.Fatalf("error fijando precio Talara: %d", recP2.Code)
	}

	// 5. Crear usuario Administrativo asignado EXCLUSIVAMENTE a sede Paita
	adminPass := "AdminPaita2026!"
	hashA, _ := auth.HashPassword(adminPass)
	adminID := uuid.New()
	adminPaita := &domain.User{
		ID:                 adminID,
		Email:              "admin.paita@madererasjt.pe",
		FullName:           "Administrativo Solo Paita",
		PasswordHash:       hashA,
		RoleID:             "administrativo",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, adminPaita)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, adminPaita.ID, []uuid.UUID{paitaID})
	adminToken, _ := auth.GenerateAccessToken(adminPaita.ID, adminPaita.Email, adminPaita.RoleID, adminPaita.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// 6. Prueba: Administrativo intenta fijar precio en Talara (fuera de su alcance) -> 403 Forbidden
	pTalaraTry, _ := json.Marshal(map[string]string{"warehouse_id": talaraID.String(), "price": "10.0000"})
	reqAdminTalara := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pTalaraTry))
	reqAdminTalara.Header.Set("Authorization", "Bearer "+adminToken)
	reqAdminTalara.Header.Set("Content-Type", "application/json")
	recAdminTalara := httptest.NewRecorder()
	env.Router.ServeHTTP(recAdminTalara, reqAdminTalara)

	if recAdminTalara.Code != http.StatusForbidden {
		t.Fatalf("FALLO DE AISLAMIENTO: Administrativo sin sede Talara no debe fijar precios en Talara. Esperado 403 Forbidden, obtenido: %d (%s)",
			recAdminTalara.Code, recAdminTalara.Body.String())
	}

	// 7. Prueba: Administrativo fija precio en Paita (dentro de su alcance) -> 200 OK
	pPaitaOk, _ := json.Marshal(map[string]string{"warehouse_id": paitaID.String(), "price": "8.8000"})
	reqAdminPaita := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pPaitaOk))
	reqAdminPaita.Header.Set("Authorization", "Bearer "+adminToken)
	reqAdminPaita.Header.Set("Content-Type", "application/json")
	recAdminPaita := httptest.NewRecorder()
	env.Router.ServeHTTP(recAdminPaita, reqAdminPaita)

	if recAdminPaita.Code != http.StatusOK {
		t.Fatalf("Administrativo debe poder fijar precio en su propia sede Paita. Obtenido: %d (%s)",
			recAdminPaita.Code, recAdminPaita.Body.String())
	}

	// 8. Crear usuario de Ventas asignado EXCLUSIVAMENTE a sede Talara
	salesPass := "SalesTalara2026!"
	hashS, _ := auth.HashPassword(salesPass)
	salesID := uuid.New()
	salesTalara := &domain.User{
		ID:                 salesID,
		Email:              "ventas.talara@madererasjt.pe",
		FullName:           "Vendedor Solo Talara",
		PasswordHash:       hashS,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, salesTalara)
	_ = env.Identity.UserRepo.AssignUserWarehouses(env.Ctx, salesTalara.ID, []uuid.UUID{talaraID})
	salesToken, _ := auth.GenerateAccessToken(salesTalara.ID, salesTalara.Email, salesTalara.RoleID, salesTalara.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// 9. Prueba: Usuario de Talara consulta variantes -> NO debe leer precios de Paita
	reqSalesGet := httptest.NewRequest(http.MethodGet, "/api/v1/catalog/variants", nil)
	reqSalesGet.Header.Set("Authorization", "Bearer "+salesToken)
	recSalesGet := httptest.NewRecorder()
	env.Router.ServeHTTP(recSalesGet, reqSalesGet)

	if recSalesGet.Code != http.StatusOK {
		t.Fatalf("error consultando variantes como vendedor de Talara: %d", recSalesGet.Code)
	}

	var variantsResp []struct {
		ID     string `json:"id"`
		Prices []struct {
			WarehouseCode string `json:"warehouse_code"`
			Price         string `json:"price"`
		} `json:"prices"`
	}
	if err := json.Unmarshal(recSalesGet.Body.Bytes(), &variantsResp); err != nil {
		t.Fatalf("error deserializando respuesta de variantes: %v (body: %s)", err, recSalesGet.Body.String())
	}

	if len(variantsResp) == 0 {
		t.Fatalf("se esperaba al menos una variante en la respuesta del vendedor de Talara (len > 0)")
	}

	talaraPriceFound := false
	targetVariantFound := false
	for _, v := range variantsResp {
		if v.ID == variantID.String() {
			targetVariantFound = true
			if len(v.Prices) != 1 {
				t.Fatalf("FALLO DE AISLAMIENTO: Vendedor de Talara debe ver exactamente 1 precio correspondiente a su sede, obtenidos: %d", len(v.Prices))
			}
			if v.Prices[0].WarehouseCode != "TALARA" {
				t.Fatalf("FALLO DE AISLAMIENTO: El precio visible debe ser estrictamente de TALARA, obtenido: %s", v.Prices[0].WarehouseCode)
			}
			if v.Prices[0].Price != "9.5000" {
				t.Errorf("precio de Talara esperado '9.5000', obtenido: %s", v.Prices[0].Price)
			}
			talaraPriceFound = true
		}
	}

	if !targetVariantFound || !talaraPriceFound {
		t.Fatalf("se esperaba encontrar la variante objetivo y el precio vigente de TALARA en la consulta del vendedor de Talara")
	}
}
