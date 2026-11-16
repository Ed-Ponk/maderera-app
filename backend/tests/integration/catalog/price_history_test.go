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

func TestCatalog_PriceHistory_PostgresClock_AndAtomicAudit(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Obtener sede Paita
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes: %v", err)
	}
	var paitaID uuid.UUID
	for _, w := range warehouses {
		if w.Code == "PAITA" {
			paitaID = w.ID
			break
		}
	}

	// 2. Crear usuario Dueño
	ownerPass := "OwnerPrice2026!"
	hash, _ := auth.HashPassword(ownerPass)
	ownerID := uuid.New()
	owner := &domain.User{
		ID:                 ownerID,
		Email:              "owner.price@madererasjt.pe",
		FullName:           "Dueño Precios",
		PasswordHash:       hash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, owner)
	ownerToken, _ := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, owner.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// 3. Crear variante de Tablón
	// Obtener producto PROD-TABLON
	products, err := env.Catalog.Repo.ListProducts(env.Ctx, "tablon")
	if err != nil || len(products) == 0 {
		t.Fatalf("no se encontró producto base tablon: %v", err)
	}
	tablonProdID := products[0].ID

	varPayload := map[string]any{
		"product_id": tablonProdID,
		"sku":        "TABLON-TORNILLO-2X8X10",
		"attributes": map[string]any{
			"especie": "tornillo",
			"calidad": "comercial",
			"espesor": "2",
			"ancho":   "8",
			"largo":   "10",
		},
	}
	vBody, _ := json.Marshal(varPayload)
	reqVar := httptest.NewRequest(http.MethodPost, "/api/v1/catalog/variants", bytes.NewReader(vBody))
	reqVar.Header.Set("Authorization", "Bearer "+ownerToken)
	reqVar.Header.Set("Content-Type", "application/json")
	recVar := httptest.NewRecorder()
	env.Router.ServeHTTP(recVar, reqVar)
	if recVar.Code != http.StatusCreated {
		t.Fatalf("fallo al crear variante: %d (%s)", recVar.Code, recVar.Body.String())
	}

	var createdVar struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recVar.Body.Bytes(), &createdVar)
	variantID, _ := uuid.Parse(createdVar.ID)

	// 4. Fijar primer precio: S/ 8.50 por pie tablar
	pricePayload1 := map[string]string{
		"warehouse_id": paitaID.String(),
		"price":        "8.5000",
	}
	pBody1, _ := json.Marshal(pricePayload1)
	reqP1 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBody1))
	reqP1.Header.Set("Authorization", "Bearer "+ownerToken)
	reqP1.Header.Set("Content-Type", "application/json")
	recP1 := httptest.NewRecorder()
	env.Router.ServeHTTP(recP1, reqP1)
	if recP1.Code != http.StatusOK {
		t.Fatalf("fallo fijando primer precio: %d (%s)", recP1.Code, recP1.Body.String())
	}

	// Verificar registro en variant_prices
	var priceID1 uuid.UUID
	var validFrom1 time.Time
	var validTo1 *time.Time
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT id, valid_from, valid_to 
		FROM variant_prices 
		WHERE variant_id = $1 AND warehouse_id = $2 AND valid_to IS NULL
	`, variantID, paitaID).Scan(&priceID1, &validFrom1, &validTo1)
	if err != nil {
		t.Fatalf("no se encontró precio vigente inicial: %v", err)
	}
	if validTo1 != nil {
		t.Errorf("primer precio vigente debe tener valid_to NULL")
	}

	// 5. Actualizar precio: S/ 9.00 por pie tablar
	// Pausa mínima para asegurar que transaction_timestamp() avance si la resolución es en ms
	time.Sleep(10 * time.Millisecond)

	pricePayload2 := map[string]string{
		"warehouse_id": paitaID.String(),
		"price":        "9.0000",
	}
	pBody2, _ := json.Marshal(pricePayload2)
	reqP2 := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBody2))
	reqP2.Header.Set("Authorization", "Bearer "+ownerToken)
	reqP2.Header.Set("Content-Type", "application/json")
	recP2 := httptest.NewRecorder()
	env.Router.ServeHTTP(recP2, reqP2)
	if recP2.Code != http.StatusOK {
		t.Fatalf("fallo actualizando segundo precio: %d (%s)", recP2.Code, recP2.Body.String())
	}

	// 6. Verificar que valid_to del precio 1 coincida exactamente con valid_from del precio 2
	var oldClosedValidTo time.Time
	err = env.Pool.QueryRow(env.Ctx, `SELECT valid_to FROM variant_prices WHERE id = $1`, priceID1).Scan(&oldClosedValidTo)
	if err != nil {
		t.Fatalf("no se pudo leer valid_to del precio cerrado: %v", err)
	}

	var newPriceID uuid.UUID
	var newValidFrom time.Time
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT id, valid_from 
		FROM variant_prices 
		WHERE variant_id = $1 AND warehouse_id = $2 AND valid_to IS NULL
	`, variantID, paitaID).Scan(&newPriceID, &newValidFrom)
	if err != nil {
		t.Fatalf("no se pudo leer nuevo precio vigente: %v", err)
	}

	// Comprobar sincronización exacta de reloj PostgreSQL transaction_timestamp()
	if !oldClosedValidTo.Equal(newValidFrom) {
		t.Errorf("reloj PostgreSQL desincronizado: valid_to anterior (%v) != valid_from nuevo (%v)", oldClosedValidTo, newValidFrom)
	}

	// 7. Verificar auditoría escrita dentro de la transacción atómica
	var auditAction, oldPriceStr, newPriceStr string
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT action, old_data->>'price', new_data->>'price'
		FROM audit_log
		WHERE entity_type = 'variant_price' AND entity_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, variantID.String()).Scan(&auditAction, &oldPriceStr, &newPriceStr)
	if err != nil {
		t.Fatalf("no se encontró entrada de auditoría para cambio de precio: %v", err)
	}

	if auditAction != "variant_price.updated" {
		t.Errorf("acción de auditoría esperada 'variant_price.updated', obtenida '%s'", auditAction)
	}
	if oldPriceStr != "8.5000" || newPriceStr != "9.0000" {
		t.Errorf("auditoría de precios incorrecta: old=%s, new=%s", oldPriceStr, newPriceStr)
	}

	// 8. Intentar fijar precio con sede inexistente o inactiva -> Rechazado antes de Begin
	fakeWarehouseID := uuid.New()
	pricePayloadFake := map[string]string{
		"warehouse_id": fakeWarehouseID.String(),
		"price":        "9.0000",
	}
	pBodyFake, _ := json.Marshal(pricePayloadFake)
	reqFake := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBodyFake))
	reqFake.Header.Set("Authorization", "Bearer "+ownerToken)
	reqFake.Header.Set("Content-Type", "application/json")
	recFake := httptest.NewRecorder()
	env.Router.ServeHTTP(recFake, reqFake)
	if recFake.Code != http.StatusConflict {
		t.Errorf("esperado 409 por sede inexistente o inactiva, obtenido: %d", recFake.Code)
	}
}
