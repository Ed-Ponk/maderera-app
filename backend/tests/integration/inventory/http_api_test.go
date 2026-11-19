package inventory_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
	"maderera/backend/internal/inventory/handlers"
	"maderera/backend/platform/auth"
	"maderera/backend/platform/httpx/response"
	"maderera/backend/tests/integration/testhelper"
)

type userAuthFixtures struct {
	OwnerToken     string
	OwnerID        uuid.UUID
	AdminToken     string
	AdminID        uuid.UUID
	VentasToken    string
	VentasID       uuid.UUID
	EncargadoToken string
	EncargadoID    uuid.UUID
	PaitaID        uuid.UUID
	TalaraID       uuid.UUID
	VariantID      uuid.UUID
}

func setupAPIUserFixtures(t *testing.T, env *testhelper.TestEnv) userAuthFixtures {
	t.Helper()

	// 1. Sedes
	var paitaID, talaraID uuid.UUID
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil {
		t.Fatalf("error listando sedes: %v", err)
	}
	for _, w := range warehouses {
		if w.Code == "PAITA" {
			paitaID = w.ID
		} else if w.Code == "TALARA" {
			talaraID = w.ID
		}
	}
	_, _ = env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = true WHERE id = $1`, talaraID)

	// 2. Variante de catálogo
	var prodID uuid.UUID
	var prodType string
	err = env.Pool.QueryRow(env.Ctx, "SELECT id, product_type_id FROM products LIMIT 1").Scan(&prodID, &prodType)
	if err != nil {
		t.Fatalf("error obteniendo producto base: %v", err)
	}

	variantID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes)
		VALUES ($1, $2, $3, $4, '{"especie":"tornillo"}'::jsonb)
	`, variantID, prodID, prodType, "tablon:tornillo:"+variantID.String()[:8])
	if err != nil {
		t.Fatalf("error creando variante de prueba: %v", err)
	}

	pass := "SecurityTest2026!"
	hash, _ := auth.HashPassword(pass)

	createToken := func(email, role string, warehouses []uuid.UUID) (uuid.UUID, string) {
		uid := uuid.New()
		_, err := env.Pool.Exec(env.Ctx, `
			INSERT INTO users (id, email, full_name, password_hash, role_id, is_active, must_change_password, token_version)
			VALUES ($1, $2, $3, $4, $5, true, false, 1)
		`, uid, email, "User "+role, hash, role)
		if err != nil {
			t.Fatalf("error insertando usuario %s: %v", email, err)
		}

		for _, wid := range warehouses {
			_, err := env.Pool.Exec(env.Ctx, `
				INSERT INTO user_warehouses (user_id, warehouse_id)
				VALUES ($1, $2)
			`, uid, wid)
			if err != nil {
				t.Fatalf("error asociando sede %s: %v", wid, err)
			}
		}

		tok, err := auth.GenerateAccessToken(uid, email, role, 1, env.Config.JWTSecret, 1*time.Hour)
		if err != nil {
			t.Fatalf("error generando token: %v", err)
		}
		return uid, tok
	}

	ownerID, ownerTok := createToken("owner.api@madererasjt.pe", "dueño", nil)
	adminID, adminTok := createToken("admin.api@madererasjt.pe", "administrativo", []uuid.UUID{paitaID, talaraID})
	ventasID, ventasTok := createToken("ventas.api@madererasjt.pe", "ventas", []uuid.UUID{paitaID, talaraID})
	encargadoID, encargadoTok := createToken("encargado.api@madererasjt.pe", "encargado_almacen", []uuid.UUID{paitaID})

	return userAuthFixtures{
		OwnerToken:     ownerTok,
		OwnerID:        ownerID,
		AdminToken:     adminTok,
		AdminID:        adminID,
		VentasToken:    ventasTok,
		VentasID:       ventasID,
		EncargadoToken: encargadoTok,
		EncargadoID:    encargadoID,
		PaitaID:        paitaID,
		TalaraID:       talaraID,
		VariantID:      variantID,
	}
}

// 1. Test Ingress: RBAC, Idempotencia, Validación de Sede
func TestInventoryAPI_Ingress_RBAC_Idempotency_And_Scope(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Caso A: Ingreso con Dueño -> 201 Created
	reqBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Maderera del Norte SAC",
		ReferenceText: "Factura-F001-1234",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 20},
		},
	}
	bodyBytes, _ := json.Marshal(reqBody)

	idempKey := "idemp-ingress-test-01"
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempKey)

	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("esperaba HTTP 201, obtuvo %d (cuerpo: %s)", w.Code, w.Body.String())
	}

	var res handlers.MovementResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("error deserializando respuesta: %v", err)
	}
	if res.DocumentID == uuid.Nil {
		t.Fatal("document_id retornado no debe ser nil")
	}

	// Caso B: Replay idempotente -> retorna el response_status guardado (201 en este caso) con header X-Idempotent-Replay y mismo document_id
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(bodyBytes))
	reqReplay.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", idempKey)

	wReplay := httptest.NewRecorder()
	env.Router.ServeHTTP(wReplay, reqReplay)

	if wReplay.Code != w.Code {
		t.Fatalf("replay debio retornar exactamente el response_status guardado (%d), pero obtuvo %d", w.Code, wReplay.Code)
	}
	if wReplay.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatal("esperaba header X-Idempotent-Replay: true")
	}
	var resReplay handlers.MovementResponse
	_ = json.Unmarshal(wReplay.Body.Bytes(), &resReplay)
	if resReplay.DocumentID != res.DocumentID {
		t.Fatalf("replay retorno documentID distinto: %s vs %s", resReplay.DocumentID, res.DocumentID)
	}

	// Caso C: Mismo Idempotency-Key con diferente cuerpo -> 409 Conflict (idempotency_hash_mismatch)
	diffBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Otro Proveedor",
		ReferenceText: "Factura-F002",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 30},
		},
	}
	diffBytes, _ := json.Marshal(diffBody)

	reqMismatch := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(diffBytes))
	reqMismatch.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqMismatch.Header.Set("Content-Type", "application/json")
	reqMismatch.Header.Set("Idempotency-Key", idempKey)

	wMismatch := httptest.NewRecorder()
	env.Router.ServeHTTP(wMismatch, reqMismatch)

	if wMismatch.Code != http.StatusConflict {
		t.Fatalf("esperaba HTTP 409 por hash mismatch, obtuvo %d (cuerpo: %s)", wMismatch.Code, wMismatch.Body.String())
	}

	// Caso D: Ventas intenta registrar ingreso -> 403 Forbidden (permission_denied)
	reqVentas := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(diffBytes))
	reqVentas.Header.Set("Authorization", "Bearer "+f.VentasToken)
	reqVentas.Header.Set("Content-Type", "application/json")
	reqVentas.Header.Set("Idempotency-Key", "ventas-ing-001")

	wVentas := httptest.NewRecorder()
	env.Router.ServeHTTP(wVentas, reqVentas)

	if wVentas.Code != http.StatusForbidden {
		t.Fatalf("ventas no debe poder registrar ingresos: esperaba HTTP 403, obtuvo %d", wVentas.Code)
	}

	// Caso E: Encargado de Paita intenta ingreso en Talara -> 403 Forbidden (warehouse_out_of_scope)
	reqScope := handlers.RegisterIngressRequest{
		WarehouseID:   f.TalaraID, // No asignada al encargado
		ReasonCode:    "compra_aserradero",
		Supplier:      "Proveedor",
		ReferenceText: "F-003",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 10},
		},
	}
	scopeBytes, _ := json.Marshal(reqScope)

	reqEncargado := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(scopeBytes))
	reqEncargado.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	reqEncargado.Header.Set("Content-Type", "application/json")
	reqEncargado.Header.Set("Idempotency-Key", "encargado-ing-001")

	wEncargado := httptest.NewRecorder()
	env.Router.ServeHTTP(wEncargado, reqEncargado)

	if wEncargado.Code != http.StatusForbidden {
		t.Fatalf("encargado fuera de sede: esperaba HTTP 403, obtuvo %d", wEncargado.Code)
	}

	// Caso F: Petición sin autenticación -> 401 Unauthorized
	reqNoAuth := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(bodyBytes))
	wNoAuth := httptest.NewRecorder()
	env.Router.ServeHTTP(wNoAuth, reqNoAuth)

	if wNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("sin auth: esperaba HTTP 401, obtuvo %d", wNoAuth.Code)
	}
}

// 2. Test Exit: Ventas, Stock Negativo y Validación de Observación
func TestInventoryAPI_Exit_RBAC_And_NegativeStockRules(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Caso A: Salida con Ventas en Talara (allow_negative_stock = true) sin stock inicial pero con observación -> 201 Created
	exitTalara := handlers.RegisterExitRequest{
		WarehouseID:   f.TalaraID,
		ReasonCode:    "venta_mostrador",
		ReferenceText: "Boleta-B001-10",
		Observations:  "Salida sin stock autorizada en Talara",
		Lines: []handlers.ExitLineItemRequest{
			{VariantID: f.VariantID, Quantity: 5},
		},
	}
	talaraBytes, _ := json.Marshal(exitTalara)

	reqTalara := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/exit", bytes.NewReader(talaraBytes))
	reqTalara.Header.Set("Authorization", "Bearer "+f.VentasToken)
	reqTalara.Header.Set("Content-Type", "application/json")
	reqTalara.Header.Set("Idempotency-Key", "exit-talara-001")

	wTalara := httptest.NewRecorder()
	env.Router.ServeHTTP(wTalara, reqTalara)

	if wTalara.Code != http.StatusCreated {
		t.Fatalf("salida en Talara con observacion debio permitirse: esperaba HTTP 201, obtuvo %d (cuerpo: %s)", wTalara.Code, wTalara.Body.String())
	}

	// Caso B: Salida con Ventas en Paita (allow_negative_stock = false) con stock 0 -> 422 Unprocessable Entity (insufficient_stock)
	exitPaita := handlers.RegisterExitRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "venta_mostrador",
		ReferenceText: "Boleta-B002-20",
		Observations:  "Intento en Paita sin stock",
		Lines: []handlers.ExitLineItemRequest{
			{VariantID: f.VariantID, Quantity: 5},
		},
	}
	paitaBytes, _ := json.Marshal(exitPaita)

	reqPaita := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/exit", bytes.NewReader(paitaBytes))
	reqPaita.Header.Set("Authorization", "Bearer "+f.VentasToken)
	reqPaita.Header.Set("Content-Type", "application/json")
	reqPaita.Header.Set("Idempotency-Key", "exit-paita-001")

	wPaita := httptest.NewRecorder()
	env.Router.ServeHTTP(wPaita, reqPaita)

	if wPaita.Code != http.StatusUnprocessableEntity {
		t.Fatalf("salida en Paita sin saldo debio rechazarse: esperaba HTTP 422, obtuvo %d (cuerpo: %s)", wPaita.Code, wPaita.Body.String())
	}
	var errEnv response.ErrorEnvelope
	_ = json.Unmarshal(wPaita.Body.Bytes(), &errEnv)
	if errEnv.Error.Code != "insufficient_stock" {
		t.Fatalf("esperaba error code 'insufficient_stock', obtuvo '%s'", errEnv.Error.Code)
	}
}

// 3. Test Stock: Verificación estricta de CERO campos de costo en DTOs y JSON
func TestInventoryAPI_Stock_ZeroCostsVerified(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Sembrar stock en Paita
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 50, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 50
	`, f.VariantID, f.PaitaID)

	// Consultar stock local por sede
	url := fmt.Sprintf("/api/v1/inventory/stock?warehouse_id=%s", f.PaitaID)
	req := httptest.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+f.VentasToken)

	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperaba HTTP 200 en stock, obtuvo %d", w.Code)
	}

	rawJSON := strings.ToLower(w.Body.String())
	prohibitedKeys := []string{"cost", "unit_cost", "total_cost", "cost_peps", "precio", "valor"}
	for _, key := range prohibitedKeys {
		if strings.Contains(rawJSON, `"`+key+`"`) {
			t.Fatalf("VIOLACION DE ARQUITECTURA: Se detectó el campo de costo '%s' en la respuesta de stock: %s", key, rawJSON)
		}
	}

	// Consultar stock consolidado
	reqCons := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/stock/consolidated", nil)
	reqCons.Header.Set("Authorization", "Bearer "+f.EncargadoToken)

	wCons := httptest.NewRecorder()
	env.Router.ServeHTTP(wCons, reqCons)

	if wCons.Code != http.StatusOK {
		t.Fatalf("esperaba HTTP 200 en stock consolidado, obtuvo %d", wCons.Code)
	}

	rawConsJSON := strings.ToLower(wCons.Body.String())
	for _, key := range prohibitedKeys {
		if strings.Contains(rawConsJSON, `"`+key+`"`) {
			t.Fatalf("VIOLACION DE ARQUITECTURA: Se detectó el campo de costo '%s' en stock consolidado: %s", key, rawConsJSON)
		}
	}
}

// 4. Test Kardex: Orden estricto por seq ASC, cálculo de resulting_stock y CERO costos
func TestInventoryAPI_Kardex_MonotonicOrdering_And_ZeroCosts(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// 1. Ingreso +20
	ingBody, _ := json.Marshal(handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		ReferenceText: "Doc-Kardex-01",
		Lines:         []handlers.IngressLineItemRequest{{VariantID: f.VariantID, Quantity: 20}},
	})
	reqIng := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBody))
	reqIng.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqIng.Header.Set("Content-Type", "application/json")
	reqIng.Header.Set("Idempotency-Key", "kardex-monotonic-ing-01")
	wIng := httptest.NewRecorder()
	env.Router.ServeHTTP(wIng, reqIng)
	if wIng.Code != http.StatusCreated {
		t.Fatalf("fallo ingreso 1: %d (%s)", wIng.Code, wIng.Body.String())
	}

	// 2. Salida -5
	exitBody, _ := json.Marshal(handlers.RegisterExitRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "venta_mostrador",
		ReferenceText: "Doc-Kardex-02",
		Lines:         []handlers.ExitLineItemRequest{{VariantID: f.VariantID, Quantity: 5}},
	})
	reqExit := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/exit", bytes.NewReader(exitBody))
	reqExit.Header.Set("Authorization", "Bearer "+f.VentasToken)
	reqExit.Header.Set("Content-Type", "application/json")
	reqExit.Header.Set("Idempotency-Key", "kardex-monotonic-exit-02")
	wExit := httptest.NewRecorder()
	env.Router.ServeHTTP(wExit, reqExit)
	if wExit.Code != http.StatusCreated {
		t.Fatalf("fallo salida: %d (%s)", wExit.Code, wExit.Body.String())
	}

	// 3. Ingreso +15
	ingBody2, _ := json.Marshal(handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		ReferenceText: "Doc-Kardex-03",
		Lines:         []handlers.IngressLineItemRequest{{VariantID: f.VariantID, Quantity: 15}},
	})
	reqIng2 := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBody2))
	reqIng2.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqIng2.Header.Set("Content-Type", "application/json")
	reqIng2.Header.Set("Idempotency-Key", "kardex-monotonic-ing-03")
	wIng2 := httptest.NewRecorder()
	env.Router.ServeHTTP(wIng2, reqIng2)
	if wIng2.Code != http.StatusCreated {
		t.Fatalf("fallo ingreso 2: %d (%s)", wIng2.Code, wIng2.Body.String())
	}

	// 4. Consultar Kardex vía HTTP
	url := fmt.Sprintf("/api/v1/inventory/kardex?warehouse_id=%s&variant_id=%s", f.PaitaID, f.VariantID)
	reqKardex := httptest.NewRequest(http.MethodGet, url, nil)
	reqKardex.Header.Set("Authorization", "Bearer "+f.OwnerToken)

	wKardex := httptest.NewRecorder()
	env.Router.ServeHTTP(wKardex, reqKardex)

	if wKardex.Code != http.StatusOK {
		t.Fatalf("esperaba HTTP 200 en kardex, obtuvo %d (cuerpo: %s)", wKardex.Code, wKardex.Body.String())
	}

	// Validar que no existan campos de costo en la respuesta serializada
	rawKardexJSON := strings.ToLower(wKardex.Body.String())
	prohibitedKeys := []string{"cost", "unit_cost", "total_cost", "cost_peps", "precio", "valor"}
	for _, key := range prohibitedKeys {
		if strings.Contains(rawKardexJSON, `"`+key+`"`) {
			t.Fatalf("VIOLACION DE ARQUITECTURA: Se detectó el campo de costo '%s' en la respuesta del Kardex: %s", key, rawKardexJSON)
		}
	}

	// Validar orden monotónico de seq y resulting_stock
	var entries []domain.KardexEntry
	if err := json.Unmarshal(wKardex.Body.Bytes(), &entries); err != nil {
		t.Fatalf("error deserializando entradas de kardex: %v", err)
	}

	if len(entries) != 3 {
		t.Fatalf("esperaba 3 entradas de kardex, obtuvo %d", len(entries))
	}

	expectedDeltas := []int{20, -5, 15}
	expectedResulting := []int{20, 15, 30}

	for i := 0; i < len(entries); i++ {
		if entries[i].QuantityDelta != expectedDeltas[i] {
			t.Errorf("entrada %d: delta esperado %d, obtuvo %d", i, expectedDeltas[i], entries[i].QuantityDelta)
		}
		if entries[i].ResultingStock != expectedResulting[i] {
			t.Errorf("entrada %d: resulting_stock esperado %d, obtuvo %d", i, expectedResulting[i], entries[i].ResultingStock)
		}
		if i > 0 && entries[i].Seq <= entries[i-1].Seq {
			t.Fatalf("violación de orden monotónico: seq entrada %d (%d) <= seq previa (%d)", i, entries[i].Seq, entries[i-1].Seq)
		}
	}
}

// 5. Textos que exceden VARCHAR devuelven HTTP 400 (CodeInvalidInput)
func TestInventoryAPI_TextExceedingVarchar_ReturnsBadRequest(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Caso A: Supplier excede VARCHAR(150) (151 caracteres)
	reqSupplierExceeded := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      strings.Repeat("A", 151),
		ReferenceText: "Factura-Valida",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 10},
		},
	}
	bodyBytes, _ := json.Marshal(reqSupplierExceeded)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "varchar-supplier-exceeded")

	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("supplier > 150 debio retornar HTTP 400, obtuvo %d (cuerpo: %s)", w.Code, w.Body.String())
	}
	var errEnv response.ErrorEnvelope
	_ = json.Unmarshal(w.Body.Bytes(), &errEnv)
	if errEnv.Error.Code != "invalid_input" {
		t.Fatalf("esperaba error code 'invalid_input', obtuvo '%s'", errEnv.Error.Code)
	}

	// Caso B: ReferenceText excede VARCHAR(255) (256 caracteres)
	reqRefExceeded := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Proveedor Valido",
		ReferenceText: strings.Repeat("B", 256),
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 10},
		},
	}
	bodyBytes2, _ := json.Marshal(reqRefExceeded)

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(bodyBytes2))
	req2.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Idempotency-Key", "varchar-ref-exceeded")

	w2 := httptest.NewRecorder()
	env.Router.ServeHTTP(w2, req2)

	if w2.Code != http.StatusBadRequest {
		t.Fatalf("reference_text > 255 debio retornar HTTP 400, obtuvo %d (cuerpo: %s)", w2.Code, w2.Body.String())
	}
	var errEnv2 response.ErrorEnvelope
	_ = json.Unmarshal(w2.Body.Bytes(), &errEnv2)
	if errEnv2.Error.Code != "invalid_input" {
		t.Fatalf("esperaba error code 'invalid_input', obtuvo '%s'", errEnv2.Error.Code)
	}
}

// 6. Falta de Idempotency-Key en mutaciones devuelve HTTP 400 (CodeInvalidInput)
func TestInventoryAPI_MissingIdempotencyKey_ReturnsBadRequest(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	body := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Proveedor",
		ReferenceText: "F-001",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 10},
		},
	}
	bodyBytes, _ := json.Marshal(body)

	// Ingress sin Idempotency-Key
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")

	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("falta de Idempotency-Key debio retornar HTTP 400, obtuvo %d", w.Code)
	}
	var errEnv response.ErrorEnvelope
	_ = json.Unmarshal(w.Body.Bytes(), &errEnv)
	if errEnv.Error.Code != "invalid_input" {
		t.Fatalf("esperaba code 'invalid_input', obtuvo '%s'", errEnv.Error.Code)
	}

	// Exit sin Idempotency-Key
	exitBody := handlers.RegisterExitRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "venta_mostrador",
		ReferenceText: "B-001",
		Lines: []handlers.ExitLineItemRequest{
			{VariantID: f.VariantID, Quantity: 5},
		},
	}
	exitBytes, _ := json.Marshal(exitBody)

	reqExit := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/exit", bytes.NewReader(exitBytes))
	reqExit.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqExit.Header.Set("Content-Type", "application/json")

	wExit := httptest.NewRecorder()
	env.Router.ServeHTTP(wExit, reqExit)

	if wExit.Code != http.StatusBadRequest {
		t.Fatalf("falta de Idempotency-Key en salida debio retornar HTTP 400, obtuvo %d", wExit.Code)
	}
}

// 7. internal_error no expone texto SQL ni detalles internos en la respuesta
func TestInventoryAPI_InternalError_MasksSQLText(t *testing.T) {
	// Verificar que el formateador HTTP response.Error enmascara cualquier error interno/SQL
	req := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/stock", nil)
	w := httptest.NewRecorder()

	rawSQLError := errors.New("ERROR: relation \"movement_documents\" does not exist (SQLSTATE 42P01): SELECT * FROM movement_documents WHERE id = $1")
	response.Error(w, req, rawSQLError)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("esperaba HTTP 500 para error interno, obtuvo %d", w.Code)
	}

	var errEnv response.ErrorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &errEnv); err != nil {
		t.Fatalf("error deserializando respuesta: %v", err)
	}

	if errEnv.Error.Code != "internal_error" {
		t.Fatalf("esperaba error code 'internal_error', obtuvo '%s'", errEnv.Error.Code)
	}

	rawBody := strings.ToUpper(w.Body.String())
	prohibitedSQLWords := []string{"SELECT", "INSERT", "UPDATE", "DELETE", "42P01", "RELATION", "TABLE", "SQLSTATE"}
	for _, word := range prohibitedSQLWords {
		if strings.Contains(rawBody, word) {
			t.Fatalf("FUGA DE INFORMACION INTERNA: la respuesta contiene texto SQL '%s': %s", word, w.Body.String())
		}
	}
}

// 8. Kardex: paginación con cursor por seq, límite máximo y alcance por sede
func TestInventoryAPI_Kardex_PaginationCursorAndWarehouseScope(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Crear 3 ingresos con timestamps y deltas conocidos
	for i := 1; i <= 3; i++ {
		ingReq := handlers.RegisterIngressRequest{
			WarehouseID:   f.PaitaID,
			ReasonCode:    "compra_aserradero",
			Supplier:      fmt.Sprintf("Proveedor-%d", i),
			ReferenceText: fmt.Sprintf("Doc-%d", i),
			Lines: []handlers.IngressLineItemRequest{
				{VariantID: f.VariantID, Quantity: 10 * i},
			},
		}
		b, _ := json.Marshal(ingReq)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("kardex-page-ing-%d", i))
		w := httptest.NewRecorder()
		env.Router.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("error creando ingreso %d: %d", i, w.Code)
		}
	}

	// 1. Consultar primera página con limit=2
	urlPage1 := fmt.Sprintf("/api/v1/inventory/kardex?warehouse_id=%s&variant_id=%s&limit=2", f.PaitaID, f.VariantID)
	reqPage1 := httptest.NewRequest(http.MethodGet, urlPage1, nil)
	reqPage1.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	wPage1 := httptest.NewRecorder()
	env.Router.ServeHTTP(wPage1, reqPage1)

	if wPage1.Code != http.StatusOK {
		t.Fatalf("esperaba HTTP 200 en kardex page 1, obtuvo %d", wPage1.Code)
	}
	var entriesPage1 []domain.KardexEntry
	_ = json.Unmarshal(wPage1.Body.Bytes(), &entriesPage1)
	if len(entriesPage1) != 2 {
		t.Fatalf("esperaba 2 entradas en pagina 1, obtuvo %d", len(entriesPage1))
	}
	lastSeq := entriesPage1[len(entriesPage1)-1].Seq

	// 2. Consultar segunda página usando cursor after_seq
	urlPage2 := fmt.Sprintf("/api/v1/inventory/kardex?warehouse_id=%s&variant_id=%s&limit=2&after_seq=%d", f.PaitaID, f.VariantID, lastSeq)
	reqPage2 := httptest.NewRequest(http.MethodGet, urlPage2, nil)
	reqPage2.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	wPage2 := httptest.NewRecorder()
	env.Router.ServeHTTP(wPage2, reqPage2)

	if wPage2.Code != http.StatusOK {
		t.Fatalf("esperaba HTTP 200 en kardex page 2, obtuvo %d", wPage2.Code)
	}
	var entriesPage2 []domain.KardexEntry
	_ = json.Unmarshal(wPage2.Body.Bytes(), &entriesPage2)
	if len(entriesPage2) != 1 {
		t.Fatalf("esperaba 1 entrada en pagina 2, obtuvo %d", len(entriesPage2))
	}
	if entriesPage2[0].Seq <= lastSeq {
		t.Fatalf("la entrada de pagina 2 (%d) debe tener seq estrictamente mayor que el cursor (%d)", entriesPage2[0].Seq, lastSeq)
	}

	// 3. Test de alcance por sede: Encargado (asignado solo a Paita) intenta consultar Kardex de Talara -> 403 warehouse_out_of_scope
	urlScopeTalara := fmt.Sprintf("/api/v1/inventory/kardex?warehouse_id=%s&variant_id=%s", f.TalaraID, f.VariantID)
	reqScope := httptest.NewRequest(http.MethodGet, urlScopeTalara, nil)
	reqScope.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	wScope := httptest.NewRecorder()
	env.Router.ServeHTTP(wScope, reqScope)

	if wScope.Code != http.StatusForbidden {
		t.Fatalf("encargado consultando sede fuera de alcance debio recibir HTTP 403, obtuvo %d", wScope.Code)
	}
	var errScope response.ErrorEnvelope
	_ = json.Unmarshal(wScope.Body.Bytes(), &errScope)
	if errScope.Error.Code != "warehouse_out_of_scope" {
		t.Fatalf("esperaba error code 'warehouse_out_of_scope', obtuvo '%s'", errScope.Error.Code)
	}
}

// 9. HTTP Test: Ajuste de inventario con RBAC, Observación obligatoria e Idempotencia
func TestInventoryAPI_Adjustment_RBAC_And_Idempotency(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// 1. Rol Ventas intenta registrar ajuste -> 403 Forbidden
	adjReqVentas := handlers.RegisterAdjustmentRequest{
		WarehouseID:  f.PaitaID,
		ReasonCode:   "ajuste_conteo_positivo",
		Observations: "Intento por ventas",
		Lines:        []handlers.AdjustmentLineItemRequest{{VariantID: f.VariantID, QuantityDelta: 5}},
	}
	bodyVentas, _ := json.Marshal(adjReqVentas)
	reqVentas := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodyVentas))
	reqVentas.Header.Set("Authorization", "Bearer "+f.VentasToken)
	reqVentas.Header.Set("Content-Type", "application/json")
	reqVentas.Header.Set("Idempotency-Key", "adj-rbac-ventas-01")
	wVentas := httptest.NewRecorder()
	env.Router.ServeHTTP(wVentas, reqVentas)
	if wVentas.Code != http.StatusForbidden {
		t.Fatalf("ventas registrando ajuste debio recibir 403, obtuvo %d", wVentas.Code)
	}

	// 2. Dueño intenta registrar ajuste sin observación obligatoria -> 422 Unprocessable / 400 Bad Request
	adjSinObs := handlers.RegisterAdjustmentRequest{
		WarehouseID:  f.PaitaID,
		ReasonCode:   "ajuste_conteo_positivo",
		Observations: "   ", // vacio
		Lines:        []handlers.AdjustmentLineItemRequest{{VariantID: f.VariantID, QuantityDelta: 5}},
	}
	bodySinObs, _ := json.Marshal(adjSinObs)
	reqSinObs := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodySinObs))
	reqSinObs.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqSinObs.Header.Set("Content-Type", "application/json")
	reqSinObs.Header.Set("Idempotency-Key", "adj-sin-obs-01")
	wSinObs := httptest.NewRecorder()
	env.Router.ServeHTTP(wSinObs, reqSinObs)
	if wSinObs.Code != http.StatusUnprocessableEntity && wSinObs.Code != http.StatusBadRequest {
		t.Fatalf("ajuste sin observacion debio ser rechazado con 422 o 400, obtuvo %d", wSinObs.Code)
	}

	// 3. Dueño registra ajuste válido con observación -> 201 Created
	adjValido := handlers.RegisterAdjustmentRequest{
		WarehouseID:  f.PaitaID,
		ReasonCode:   "ajuste_conteo_positivo",
		Observations: "Ajuste por conteo fisico semestral",
		Lines:        []handlers.AdjustmentLineItemRequest{{VariantID: f.VariantID, QuantityDelta: 8}},
	}
	bodyValido, _ := json.Marshal(adjValido)
	reqValido := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodyValido))
	reqValido.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqValido.Header.Set("Content-Type", "application/json")
	reqValido.Header.Set("Idempotency-Key", "adj-valid-idemp-01")
	wValido := httptest.NewRecorder()
	env.Router.ServeHTTP(wValido, reqValido)
	if wValido.Code != http.StatusCreated {
		t.Fatalf("dueño debio registrar ajuste exitosamente (201), obtuvo %d (%s)", wValido.Code, wValido.Body.String())
	}

	// 4. Replay con misma clave y mismo body -> 201 Created + X-Idempotent-Replay
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodyValido))
	reqReplay.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", "adj-valid-idemp-01")
	wReplay := httptest.NewRecorder()
	env.Router.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != wValido.Code {
		t.Fatalf("replay debio devolver status %d, obtuvo %d", wValido.Code, wReplay.Code)
	}
	if wReplay.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("replay debio incluir cabecera X-Idempotent-Replay: true")
	}

	// 5. Misma clave con body distinto -> 409 Conflict
	adjConflict := handlers.RegisterAdjustmentRequest{
		WarehouseID:  f.PaitaID,
		ReasonCode:   "ajuste_conteo_positivo",
		Observations: "Cuerpo modificado para provocar conflicto",
		Lines:        []handlers.AdjustmentLineItemRequest{{VariantID: f.VariantID, QuantityDelta: 12}},
	}
	bodyConflict, _ := json.Marshal(adjConflict)
	reqConflict := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodyConflict))
	reqConflict.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqConflict.Header.Set("Content-Type", "application/json")
	reqConflict.Header.Set("Idempotency-Key", "adj-valid-idemp-01")
	wConflict := httptest.NewRecorder()
	env.Router.ServeHTTP(wConflict, reqConflict)
	if wConflict.Code != http.StatusConflict {
		t.Fatalf("mismo key con body distinto debio devolver 409 Conflict, obtuvo %d", wConflict.Code)
	}
}

// 10. HTTP Test: Reversión de documento completo con RBAC e Idempotencia
func TestInventoryAPI_Reversal_RBAC_And_Idempotency(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Crear documento inicial de ingreso
	ingBody, _ := json.Marshal(handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		ReferenceText: "Fac-001-ReversionTest",
		Lines:         []handlers.IngressLineItemRequest{{VariantID: f.VariantID, Quantity: 15}},
	})
	reqIng := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBody))
	reqIng.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqIng.Header.Set("Content-Type", "application/json")
	reqIng.Header.Set("Idempotency-Key", "rev-target-ing-01")
	wIng := httptest.NewRecorder()
	env.Router.ServeHTTP(wIng, reqIng)
	if wIng.Code != http.StatusCreated {
		t.Fatalf("ingreso previo fallo: %d", wIng.Code)
	}
	var ingRes handlers.MovementResponse
	_ = json.Unmarshal(wIng.Body.Bytes(), &ingRes)

	// 1. Ventas intenta revertir -> 403 Forbidden
	revReqVentas := handlers.RegisterReversalRequest{
		DocumentID:   ingRes.DocumentID,
		ReasonCode:   "anulacion_error",
		Observations: "Intento reversion por ventas",
	}
	bodyRevVentas, _ := json.Marshal(revReqVentas)
	reqRevVentas := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reversals", bytes.NewReader(bodyRevVentas))
	reqRevVentas.Header.Set("Authorization", "Bearer "+f.VentasToken)
	reqRevVentas.Header.Set("Content-Type", "application/json")
	reqRevVentas.Header.Set("Idempotency-Key", "rev-ventas-idemp-01")
	wRevVentas := httptest.NewRecorder()
	env.Router.ServeHTTP(wRevVentas, reqRevVentas)
	if wRevVentas.Code != http.StatusForbidden {
		t.Fatalf("ventas intentando revertir debio recibir 403, obtuvo %d", wRevVentas.Code)
	}

	// 2. Dueño revierte exitosamente el ingreso original -> 201 Created
	revReqOwner := handlers.RegisterReversalRequest{
		DocumentID:   ingRes.DocumentID,
		ReasonCode:   "anulacion_error",
		Observations: "Error de digitacion en compra aserradero",
	}
	bodyRevOwner, _ := json.Marshal(revReqOwner)
	reqRevOwner := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reversals", bytes.NewReader(bodyRevOwner))
	reqRevOwner.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqRevOwner.Header.Set("Content-Type", "application/json")
	reqRevOwner.Header.Set("Idempotency-Key", "rev-owner-idemp-01")
	wRevOwner := httptest.NewRecorder()
	env.Router.ServeHTTP(wRevOwner, reqRevOwner)
	if wRevOwner.Code != http.StatusCreated {
		t.Fatalf("dueño debio revertir exitosamente (201), obtuvo %d (%s)", wRevOwner.Code, wRevOwner.Body.String())
	}

	// 3. Replay con misma clave de idempotencia -> 201 Created + X-Idempotent-Replay
	reqRevReplay := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reversals", bytes.NewReader(bodyRevOwner))
	reqRevReplay.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqRevReplay.Header.Set("Content-Type", "application/json")
	reqRevReplay.Header.Set("Idempotency-Key", "rev-owner-idemp-01")
	wRevReplay := httptest.NewRecorder()
	env.Router.ServeHTTP(wRevReplay, reqRevReplay)
	if wRevReplay.Code != wRevOwner.Code {
		t.Fatalf("replay de reversion debio devolver %d, obtuvo %d", wRevOwner.Code, wRevReplay.Code)
	}
	if wRevReplay.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("replay debio incluir cabecera X-Idempotent-Replay: true")
	}

	// 4. Intentar revertir el mismo documento con OTRA clave de idempotencia -> 409 Conflict (documento ya revertido)
	reqRevDupl := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reversals", bytes.NewReader(bodyRevOwner))
	reqRevDupl.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqRevDupl.Header.Set("Content-Type", "application/json")
	reqRevDupl.Header.Set("Idempotency-Key", "rev-otra-clave-dupl-01")
	wRevDupl := httptest.NewRecorder()
	env.Router.ServeHTTP(wRevDupl, reqRevDupl)
	if wRevDupl.Code != http.StatusConflict {
		t.Fatalf("segunda reversion con distinta clave debio devolver 409 Conflict, obtuvo %d (%s)", wRevDupl.Code, wRevDupl.Body.String())
	}
}

// 11. HTTP Test: Conciliación de saldos con RBAC (REPEATABLE READ READ ONLY)
func TestInventoryAPI_Reconciliation_RBAC(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// 1. Ventas intenta ejecutar conciliación -> 403 Forbidden
	reqVentas := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reconciliation", nil)
	reqVentas.Header.Set("Authorization", "Bearer "+f.VentasToken)
	wVentas := httptest.NewRecorder()
	env.Router.ServeHTTP(wVentas, reqVentas)
	if wVentas.Code != http.StatusForbidden {
		t.Fatalf("ventas ejecutando conciliacion debio recibir 403, obtuvo %d", wVentas.Code)
	}

	// 2. Encargado intenta ejecutar conciliación -> 403 Forbidden
	reqEncargado := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reconciliation", nil)
	reqEncargado.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	wEncargado := httptest.NewRecorder()
	env.Router.ServeHTTP(wEncargado, reqEncargado)
	if wEncargado.Code != http.StatusForbidden {
		t.Fatalf("encargado ejecutando conciliacion debio recibir 403, obtuvo %d", wEncargado.Code)
	}

	// 3. Dueño ejecuta conciliación -> 200 OK
	reqOwner := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reconciliation", nil)
	reqOwner.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	wOwner := httptest.NewRecorder()
	env.Router.ServeHTTP(wOwner, reqOwner)
	if wOwner.Code != http.StatusOK {
		t.Fatalf("dueño ejecutando conciliacion debio recibir 200 OK, obtuvo %d (%s)", wOwner.Code, wOwner.Body.String())
	}

	var recRes handlers.ReconciliationResponse
	if err := json.Unmarshal(wOwner.Body.Bytes(), &recRes); err != nil {
		t.Fatalf("error deserializando respuesta de conciliacion: %v", err)
	}
	if recRes.TotalDiscrepancies < 0 || recRes.AlertsEmitted < 0 {
		t.Fatalf("reporte de conciliacion invalido: %+v", recRes)
	}
}

// 12. HTTP Test: Conciliación detecta discrepancia inducida a mano en stock_balances (Invariante 9)
func TestInventoryAPI_Reconciliation_DetectsManualDiscrepancy_Invariant9(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// 1. Ingreso legítimo de 10 unidades
	ingBody, _ := json.Marshal(handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		ReferenceText: "Doc-Setup-Conciliation",
		Lines:         []handlers.IngressLineItemRequest{{VariantID: f.VariantID, Quantity: 10}},
	})
	reqIng := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBody))
	reqIng.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqIng.Header.Set("Content-Type", "application/json")
	reqIng.Header.Set("Idempotency-Key", "concil-setup-ing-01")
	wIng := httptest.NewRecorder()
	env.Router.ServeHTTP(wIng, reqIng)
	if wIng.Code != http.StatusCreated {
		t.Fatalf("ingreso previo fallo: %d", wIng.Code)
	}

	// 2. Alterar manualmente el saldo en stock_balances a 25 (+15 de discrepancia inducida)
	_, err := env.Pool.Exec(env.Ctx, `
		UPDATE stock_balances 
		SET current_stock = 25 
		WHERE variant_id = $1 AND warehouse_id = $2
	`, f.VariantID, f.PaitaID)
	if err != nil {
		t.Fatalf("error alterando stock_balances a mano: %v", err)
	}

	// 3. Ejecutar conciliación vía HTTP POST /api/v1/inventory/reconciliation
	reqReconcile := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reconciliation", nil)
	reqReconcile.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	wReconcile := httptest.NewRecorder()
	env.Router.ServeHTTP(wReconcile, reqReconcile)

	if wReconcile.Code != http.StatusOK {
		t.Fatalf("esperaba HTTP 200 en conciliacion, obtuvo %d (%s)", wReconcile.Code, wReconcile.Body.String())
	}

	var recRes struct {
		TotalDiscrepancies int `json:"total_discrepancies"`
		AlertsEmitted      int `json:"alerts_emitted"`
		Discrepancies      []struct {
			VariantID       uuid.UUID `json:"variant_id"`
			WarehouseID     uuid.UUID `json:"warehouse_id"`
			CurrentStock    int       `json:"current_stock"`
			CalculatedStock int       `json:"calculated_stock"`
			Difference      int       `json:"difference"`
		} `json:"discrepancies"`
	}
	if err := json.Unmarshal(wReconcile.Body.Bytes(), &recRes); err != nil {
		t.Fatalf("error parseando reporte de conciliacion: %v", err)
	}

	if recRes.TotalDiscrepancies != 1 {
		t.Fatalf("esperaba exactamente 1 discrepancia detectada, obtuvo %d", recRes.TotalDiscrepancies)
	}
	disc := recRes.Discrepancies[0]
	if disc.CurrentStock != 25 || disc.CalculatedStock != 10 || disc.Difference != 15 {
		t.Fatalf("discrepancia incorrecta: actual=%d, calculado=%d, dif=%d",
			disc.CurrentStock, disc.CalculatedStock, disc.Difference)
	}

	// 4. Invariante 9: La conciliación NUNCA altera ni corrige saldos automáticamente
	var curStock int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, f.VariantID, f.PaitaID).Scan(&curStock)

	if curStock != 25 {
		t.Fatalf("VIOLACION DE INVARIANTE 9: La conciliacion modifico el saldo: esperado 25, actual en BD %d", curStock)
	}
}

// 13. HTTP Test: Ajuste sin motivo es rechazado (400) y con motivo válido aparece en el Kardex
func TestInventoryAPI_Adjustment_MissingReason_And_AppearsInKardexList(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// A. Ajuste sin motivo -> 400 Bad Request
	adjSinMotivo := handlers.RegisterAdjustmentRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "", // sin motivo
		Observations:  "Ajuste faltante de motivo",
		Lines:         []handlers.AdjustmentLineItemRequest{{VariantID: f.VariantID, QuantityDelta: 7}},
	}
	bodySinMotivo, _ := json.Marshal(adjSinMotivo)
	reqSinMotivo := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodySinMotivo))
	reqSinMotivo.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqSinMotivo.Header.Set("Content-Type", "application/json")
	reqSinMotivo.Header.Set("Idempotency-Key", "adj-no-reason-test")
	wSinMotivo := httptest.NewRecorder()
	env.Router.ServeHTTP(wSinMotivo, reqSinMotivo)

	if wSinMotivo.Code != http.StatusBadRequest {
		t.Fatalf("ajuste sin motivo debio devolver HTTP 400, obtuvo %d (%s)", wSinMotivo.Code, wSinMotivo.Body.String())
	}

	// B. Ajuste con motivo válido -> 201 Created
	adjConMotivo := handlers.RegisterAdjustmentRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "ajuste_conteo_positivo",
		Observations:  "Conteo fisico sobrante auditado",
		Lines:         []handlers.AdjustmentLineItemRequest{{VariantID: f.VariantID, QuantityDelta: 7}},
	}
	bodyConMotivo, _ := json.Marshal(adjConMotivo)
	reqConMotivo := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodyConMotivo))
	reqConMotivo.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqConMotivo.Header.Set("Content-Type", "application/json")
	reqConMotivo.Header.Set("Idempotency-Key", "adj-with-reason-test")
	wConMotivo := httptest.NewRecorder()
	env.Router.ServeHTTP(wConMotivo, reqConMotivo)

	if wConMotivo.Code != http.StatusCreated {
		t.Fatalf("ajuste con motivo valido debio devolver HTTP 201, obtuvo %d (%s)", wConMotivo.Code, wConMotivo.Body.String())
	}

	// C. Consultar listado de Kardex y verificar que el movimiento de ajuste aparece con sus datos
	urlKardex := fmt.Sprintf("/api/v1/inventory/kardex?warehouse_id=%s&variant_id=%s", f.PaitaID, f.VariantID)
	reqKardex := httptest.NewRequest(http.MethodGet, urlKardex, nil)
	reqKardex.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	wKardex := httptest.NewRecorder()
	env.Router.ServeHTTP(wKardex, reqKardex)

	if wKardex.Code != http.StatusOK {
		t.Fatalf("consulta de kardex debio devolver HTTP 200, obtuvo %d", wKardex.Code)
	}

	var kardexEntries []domain.KardexEntry
	if err := json.Unmarshal(wKardex.Body.Bytes(), &kardexEntries); err != nil {
		t.Fatalf("error parseando entradas de kardex: %v", err)
	}

	var foundAdjustment bool
	for _, entry := range kardexEntries {
		if entry.DocumentType == "ajuste" && entry.ReasonCode == "ajuste_conteo_positivo" {
			foundAdjustment = true
			if entry.QuantityDelta != 7 {
				t.Errorf("delta de ajuste esperado 7, obtenido %d", entry.QuantityDelta)
			}
			if entry.Observations != "Conteo fisico sobrante auditado" {
				t.Errorf("observacion esperada 'Conteo fisico sobrante auditado', obtenida '%s'", entry.Observations)
			}
		}
	}

	if !foundAdjustment {
		t.Fatalf("el ajuste registrado no aparecio en el listado de kardex: %+v", kardexEntries)
	}
}

// 14. HTTP Test: Listado de ajustes para dueño/administrativo con RBAC (ventas/encargado = 403)
func TestInventoryAPI_ListAdjustments_RBAC(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// 1. Sembrar un ajuste previo con Dueño
	adjReq := handlers.RegisterAdjustmentRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "ajuste_conteo_positivo",
		Observations:  "Ajuste auditado para prueba de listado",
		Lines:         []handlers.AdjustmentLineItemRequest{{VariantID: f.VariantID, QuantityDelta: 5}},
	}
	bodyAdj, _ := json.Marshal(adjReq)
	reqAdj := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/adjust", bytes.NewReader(bodyAdj))
	reqAdj.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	reqAdj.Header.Set("Content-Type", "application/json")
	reqAdj.Header.Set("Idempotency-Key", "seed-adj-for-list-01")
	wAdj := httptest.NewRecorder()
	env.Router.ServeHTTP(wAdj, reqAdj)
	if wAdj.Code != http.StatusCreated {
		t.Fatalf("fallo creando ajuste inicial: %d (%s)", wAdj.Code, wAdj.Body.String())
	}

	var adjRes handlers.MovementResponse
	_ = json.Unmarshal(wAdj.Body.Bytes(), &adjRes)

	// 2. Ventas intenta listar ajustes -> 403 Forbidden
	reqVentas := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/adjustments", nil)
	reqVentas.Header.Set("Authorization", "Bearer "+f.VentasToken)
	wVentas := httptest.NewRecorder()
	env.Router.ServeHTTP(wVentas, reqVentas)
	if wVentas.Code != http.StatusForbidden {
		t.Fatalf("ventas consultando listado de ajustes debio recibir 403 Forbidden, obtuvo %d (%s)", wVentas.Code, wVentas.Body.String())
	}

	// 3. Encargado intenta listar ajustes -> 403 Forbidden
	reqEncargado := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/adjustments", nil)
	reqEncargado.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	wEncargado := httptest.NewRecorder()
	env.Router.ServeHTTP(wEncargado, reqEncargado)
	if wEncargado.Code != http.StatusForbidden {
		t.Fatalf("encargado consultando listado de ajustes debio recibir 403 Forbidden, obtuvo %d (%s)", wEncargado.Code, wEncargado.Body.String())
	}

	// 4. Administrativo con acceso a Paita y Talara lista ajustes -> 200 OK
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/adjustments", nil)
	reqAdmin.Header.Set("Authorization", "Bearer "+f.AdminToken)
	wAdmin := httptest.NewRecorder()
	env.Router.ServeHTTP(wAdmin, reqAdmin)
	if wAdmin.Code != http.StatusOK {
		t.Fatalf("administrativo consultando listado de ajustes debio recibir 200 OK, obtuvo %d (%s)", wAdmin.Code, wAdmin.Body.String())
	}

	var adminResults []domain.AdjustmentSummary
	if err := json.Unmarshal(wAdmin.Body.Bytes(), &adminResults); err != nil {
		t.Fatalf("error parseando respuesta de listado de ajustes: %v", err)
	}
	if len(adminResults) == 0 {
		t.Fatal("administrativo debio recibir al menos un ajuste en el listado")
	}

	// 5. Dueño lista ajustes con filtro de sede -> 200 OK y aserción de contenido completo
	reqOwner := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/adjustments?warehouse_id="+f.PaitaID.String(), nil)
	reqOwner.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	wOwner := httptest.NewRecorder()
	env.Router.ServeHTTP(wOwner, reqOwner)
	if wOwner.Code != http.StatusOK {
		t.Fatalf("dueno consultando listado de ajustes debio recibir 200 OK, obtuvo %d (%s)", wOwner.Code, wOwner.Body.String())
	}

	var ownerResults []domain.AdjustmentSummary
	if err := json.Unmarshal(wOwner.Body.Bytes(), &ownerResults); err != nil {
		t.Fatalf("error parseando respuesta de listado de ajustes para dueno: %v", err)
	}
	if len(ownerResults) == 0 {
		t.Fatal("dueno debio recibir al menos un ajuste en el listado")
	}

	adjFound := ownerResults[0]
	if adjFound.DocumentID != adjRes.DocumentID {
		t.Errorf("document_id esperado %s, obtenido %s", adjRes.DocumentID, adjFound.DocumentID)
	}
	if adjFound.WarehouseID != f.PaitaID {
		t.Errorf("warehouse_id esperado %s, obtenido %s", f.PaitaID, adjFound.WarehouseID)
	}
	if adjFound.CreatedBy != f.OwnerID {
		t.Errorf("created_by/usuario esperado %s, obtenido %s", f.OwnerID, adjFound.CreatedBy)
	}
	if adjFound.ReasonCode != "ajuste_conteo_positivo" {
		t.Errorf("reason_code esperado 'ajuste_conteo_positivo', obtenido '%s'", adjFound.ReasonCode)
	}
	if adjFound.Observations != "Ajuste auditado para prueba de listado" {
		t.Errorf("observaciones esperadas 'Ajuste auditado para prueba de listado', obtenido '%s'", adjFound.Observations)
	}
	if len(adjFound.Lines) != 1 || adjFound.Lines[0].VariantID != f.VariantID || adjFound.Lines[0].QuantityDelta != 5 {
		t.Errorf("lineas de ajuste no coinciden con delta +5 y variante: %+v", adjFound.Lines)
	}

	// 6. Administrativo asignado EXCLUSIVAMENTE a Talara (sin Paita)
	adminTalaraID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO users (id, email, full_name, password_hash, role_id, is_active, must_change_password, token_version)
		VALUES ($1, $2, $3, $4, 'administrativo', true, false, 1)
	`, adminTalaraID, "admin.talara@madererasjt.pe", "Admin Talara", "hash-admin-talara")
	if err != nil {
		t.Fatalf("error creando admin talara: %v", err)
	}
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO user_warehouses (user_id, warehouse_id)
		VALUES ($1, $2)
	`, adminTalaraID, f.TalaraID)
	if err != nil {
		t.Fatalf("error asociando sede talara: %v", err)
	}
	adminTalaraTok, err := auth.GenerateAccessToken(adminTalaraID, "admin.talara@madererasjt.pe", "administrativo", 1, env.Config.JWTSecret, 1*time.Hour)
	if err != nil {
		t.Fatalf("error generando token admin talara: %v", err)
	}

	// 6.a Consulta general: solo ve sus sedes (Talara), por lo que NO debe ver el ajuste de Paita
	reqAdminTalara := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/adjustments", nil)
	reqAdminTalara.Header.Set("Authorization", "Bearer "+adminTalaraTok)
	wAdminTalara := httptest.NewRecorder()
	env.Router.ServeHTTP(wAdminTalara, reqAdminTalara)
	if wAdminTalara.Code != http.StatusOK {
		t.Fatalf("admin talara debio recibir 200 OK, obtuvo %d (%s)", wAdminTalara.Code, wAdminTalara.Body.String())
	}
	var talaraResults []domain.AdjustmentSummary
	_ = json.Unmarshal(wAdminTalara.Body.Bytes(), &talaraResults)
	for _, a := range talaraResults {
		if a.WarehouseID == f.PaitaID {
			t.Fatalf("ADMINISTRATIVO SIN PAITA NO DEBE VER AJUSTES DE PAITA: %+v", a)
		}
	}

	// 6.b Consulta explícita a la sede Paita: debe ser rechazada con 403 Forbidden (warehouse_out_of_scope)
	reqAdminTalaraPaita := httptest.NewRequest(http.MethodGet, "/api/v1/inventory/adjustments?warehouse_id="+f.PaitaID.String(), nil)
	reqAdminTalaraPaita.Header.Set("Authorization", "Bearer "+adminTalaraTok)
	wAdminTalaraPaita := httptest.NewRecorder()
	env.Router.ServeHTTP(wAdminTalaraPaita, reqAdminTalaraPaita)
	if wAdminTalaraPaita.Code != http.StatusForbidden {
		t.Fatalf("admin talara consultando paita debio recibir 403 Forbidden, obtuvo %d (%s)", wAdminTalaraPaita.Code, wAdminTalaraPaita.Body.String())
	}
}
