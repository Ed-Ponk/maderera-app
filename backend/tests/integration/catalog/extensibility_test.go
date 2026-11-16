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

func TestCatalog_Extensibility_NewProductTypePurelyWithData_AndRejectDuplicates(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Crear un usuario Dueño autenticado para ejecutar operaciones del catálogo
	ownerPass := "OwnerSecret2026!"
	hash, err := auth.HashPassword(ownerPass)
	if err != nil {
		t.Fatalf("error hasheando clave: %v", err)
	}

	ownerID := uuid.New()
	owner := &domain.User{
		ID:                 ownerID,
		Email:              "owner.extensibility@madererasjt.pe",
		FullName:           "Dueño Extensibilidad",
		PasswordHash:       hash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, owner); err != nil {
		t.Fatalf("error creando usuario dueño: %v", err)
	}

	ownerToken, err := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, owner.TokenVersion, env.Config.JWTSecret, 1*time.Hour)
	if err != nil {
		t.Fatalf("error generando token dueño: %v", err)
	}

	// 2. Ejecutar exactamente el SQL de extensibilidad del plan aprobado (sin migraciones de código)
	// Inserta el tipo "liston" con ID fijo de prueba y sus definiciones de atributos
	listonSQL := `
		-- 1. Crear tipo de producto 'liston'
		INSERT INTO product_types (id, name, description, measure_profile, price_unit)
		VALUES ('b3c1a8e2-0000-0000-0000-000000000001', 'Listonería', 'Madera en listones para marcos y remates', 'pie_tablar', 'pie_tablar');

		-- 2. Definir sus atributos en una sola sentencia respetando CHECKs
		INSERT INTO attribute_definitions (product_type_id, attribute_code, name, data_type, canonical_unit, options, is_required, display_order)
		VALUES 
		  ('b3c1a8e2-0000-0000-0000-000000000001', 'calidad', 'Calidad Comercial', 'enum', NULL, '["comercial", "selecta"]'::jsonb, true, 1),
		  ('b3c1a8e2-0000-0000-0000-000000000001', 'espesor', 'Espesor', 'numero', 'in', '[]'::jsonb, true, 2),
		  ('b3c1a8e2-0000-0000-0000-000000000001', 'ancho', 'Ancho', 'numero', 'in', '[]'::jsonb, true, 3),
		  ('b3c1a8e2-0000-0000-0000-000000000001', 'largo', 'Largo', 'numero', 'ft', '[]'::jsonb, true, 4);
	`
	_, err = env.Pool.Exec(env.Ctx, listonSQL)
	if err != nil {
		t.Fatalf("FALLO al ejecutar SQL de extensibilidad para 'liston': %v", err)
	}

	// 3. Crear producto de Listonería mediante la API
	prodPayload := map[string]string{
		"product_type_id": "b3c1a8e2-0000-0000-0000-000000000001",
		"code":            "PROD-LISTON",
		"name":            "Listones de Madera Pino",
		"description":     "Listones cepillados para marcos",
	}
	prodBody, _ := json.Marshal(prodPayload)

	reqProd := httptest.NewRequest(http.MethodPost, "/api/v1/catalog/products", bytes.NewReader(prodBody))
	reqProd.Header.Set("Authorization", "Bearer "+ownerToken)
	reqProd.Header.Set("Content-Type", "application/json")
	recProd := httptest.NewRecorder()

	env.Router.ServeHTTP(recProd, reqProd)
	if recProd.Code != http.StatusCreated {
		t.Fatalf("esperado 201 al crear producto de liston, obtenido: %d (body: %s)", recProd.Code, recProd.Body.String())
	}

	var createdProd struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recProd.Body.Bytes(), &createdProd)
	productUUID, err := uuid.Parse(createdProd.ID)
	if err != nil {
		t.Fatalf("ID de producto inválido: %v", err)
	}

	// 4. Crear la primera variante de listón: 2" x 2" x 8'
	variantPayload := map[string]any{
		"product_id": productUUID,
		"sku":        "LISTON-2X2X8-COM",
		"attributes": map[string]any{
			"calidad": "comercial",
			"espesor": "2",
			"ancho":   "2",
			"largo":   "8",
		},
	}
	vBody, _ := json.Marshal(variantPayload)

	reqVar := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/products/%s/variants", productUUID), bytes.NewReader(vBody))
	reqVar.Header.Set("Authorization", "Bearer "+ownerToken)
	reqVar.Header.Set("Content-Type", "application/json")
	recVar := httptest.NewRecorder()

	env.Router.ServeHTTP(recVar, reqVar)
	if recVar.Code != http.StatusCreated {
		t.Fatalf("esperado 201 al crear variante de listón, obtenido: %d (body: %s)", recVar.Code, recVar.Body.String())
	}

	var varResp struct {
		ID            string `json:"id"`
		CanonicalKey  string `json:"canonical_key"`
		NominalVolume *struct {
			BoardFeet   string `json:"board_feet"`
			CubicMeters string `json:"cubic_meters"`
		} `json:"nominal_volume"`
	}
	_ = json.Unmarshal(recVar.Body.Bytes(), &varResp)

	// Verificar clave canónica determinista
	expectedKey := `{"ancho":"2","calidad":"comercial","espesor":"2","largo":"8"}`
	if varResp.CanonicalKey != expectedKey {
		t.Errorf("clave canónica esperada '%s', obtenida '%s'", expectedKey, varResp.CanonicalKey)
	}

	// 5. Criterio de Aceptación Crítico: Intentar duplicar la variante
	// Enviamos atributos idénticos semánticamente con diferente formato ("COMERCIAL", 2.0, "8.0") y diferente SKU
	duplicatePayload := map[string]any{
		"product_id": productUUID,
		"sku":        "OTRO-SKU-DUPLICADO",
		"attributes": map[string]any{
			"calidad": "COMERCIAL",
			"espesor": 2.0,
			"ancho":   "2.00",
			"largo":   "8.0",
		},
	}
	dupBody, _ := json.Marshal(duplicatePayload)

	reqDup := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/products/%s/variants", productUUID), bytes.NewReader(dupBody))
	reqDup.Header.Set("Authorization", "Bearer "+ownerToken)
	reqDup.Header.Set("Content-Type", "application/json")
	recDup := httptest.NewRecorder()

	env.Router.ServeHTTP(recDup, reqDup)

	// La base de datos debe rechazar la duplicación con 409 Conflict
	if recDup.Code != http.StatusConflict {
		t.Fatalf("FALLO DE INTEGRIDAD: Dos variantes iguales no deben duplicarse. Esperado código 409 Conflict, obtenido %d (body: %s)",
			recDup.Code, recDup.Body.String())
	}

	var errResp struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(recDup.Body.Bytes(), &errResp)
	if errResp.Error.Code != "duplicate_variant" {
		t.Errorf("código de error esperado 'duplicate_variant', obtenido '%s'", errResp.Error.Code)
	}

	// 6. Consultar la variante por ID y verificar cubicación derivada
	reqGet := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/catalog/variants/%s", varResp.ID), nil)
	reqGet.Header.Set("Authorization", "Bearer "+ownerToken)
	recGet := httptest.NewRecorder()

	env.Router.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("esperado 200 al consultar variante, obtenido: %d", recGet.Code)
	}

	var getResp struct {
		NominalVolume *struct {
			BoardFeet   string `json:"board_feet"`
			CubicMeters string `json:"cubic_meters"`
		} `json:"nominal_volume"`
	}
	_ = json.Unmarshal(recGet.Body.Bytes(), &getResp)

	// (2 * 2 * 8) / 12 = 32 / 12 = 8 / 3 = 2.6666... => 2.67 pt
	if getResp.NominalVolume == nil || getResp.NominalVolume.BoardFeet != "2.67" {
		t.Errorf("volumen nominal en pt esperado '2.67', obtenido: %+v", getResp.NominalVolume)
	}
}
