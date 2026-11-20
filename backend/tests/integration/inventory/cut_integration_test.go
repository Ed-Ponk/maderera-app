package inventory_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/handlers"
	"maderera/backend/tests/integration/testhelper"
)

// setupCutFixtures crea las variantes dimensionales requeridas para probar cortes de madera y triplay.
func setupCutFixtures(t *testing.T, env *testhelper.TestEnv) (uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()

	// 1. Producto base para Tablón
	var tablonProdID uuid.UUID
	err := env.Pool.QueryRow(env.Ctx, `SELECT id FROM products WHERE product_type_id = 'tablon' LIMIT 1`).Scan(&tablonProdID)
	if err != nil {
		// Crear producto tablón si no existe
		tablonProdID = uuid.New()
		_, err = env.Pool.Exec(env.Ctx, `
			INSERT INTO products (id, product_type_id, name, is_active)
			VALUES ($1, 'tablon', 'Tablón de Madera Tornillo', true)
		`, tablonProdID)
		if err != nil {
			t.Fatalf("error creando producto tablon: %v", err)
		}
	}

	// 2. Variantes de Tablón:
	// - Original: 2" x 8" x 10' -> 13.3333 PT
	// - Retazo A: 2" x 8" x 6'  -> 8.0000 PT
	// - Retazo B: 2" x 8" x 4'  -> 5.3333 PT
	tablon10ID := uuid.New()
	tablon6ID := uuid.New()
	tablon4ID := uuid.New()

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes, is_active)
		VALUES
		($1, $4, 'tablon', $5, '{"especie":"tornillo","espesor":2,"ancho":8,"largo":10}'::jsonb, true),
		($2, $4, 'tablon', $6, '{"especie":"tornillo","espesor":2,"ancho":8,"largo":6}'::jsonb, true),
		($3, $4, 'tablon', $7, '{"especie":"tornillo","espesor":2,"ancho":8,"largo":4}'::jsonb, true)
	`, tablon10ID, tablon6ID, tablon4ID, tablonProdID,
		"tablon:tornillo:2x8x10-"+tablon10ID.String()[:6],
		"tablon:tornillo:2x8x6-"+tablon6ID.String()[:6],
		"tablon:tornillo:2x8x4-"+tablon4ID.String()[:6],
	)
	if err != nil {
		t.Fatalf("error sembrando variantes de tablon: %v", err)
	}

	// 3. Producto base para Triplay
	var triplayProdID uuid.UUID
	err = env.Pool.QueryRow(env.Ctx, `SELECT id FROM products WHERE product_type_id = 'triplay' LIMIT 1`).Scan(&triplayProdID)
	if err != nil {
		triplayProdID = uuid.New()
		_, err = env.Pool.Exec(env.Ctx, `
			INSERT INTO products (id, product_type_id, name, is_active)
			VALUES ($1, 'triplay', 'Tablero Triplay Fenólico', true)
		`, triplayProdID)
		if err != nil {
			t.Fatalf("error creando producto triplay: %v", err)
		}
	}

	// 4. Variantes de Triplay:
	// - Original: 1.22m x 2.44m -> 2.9768 m2
	// - Mitad: 1.22m x 1.22m    -> 1.4884 m2
	triplayOrigID := uuid.New()
	triplayHalfID := uuid.New()

	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes, is_active)
		VALUES
		($1, $3, 'triplay', $4, '{"tipo":"fenolico","marca":"Lupuna","espesor_mm":18,"ancho":1.22,"largo":2.44}'::jsonb, true),
		($2, $3, 'triplay', $5, '{"tipo":"fenolico","marca":"Lupuna","espesor_mm":18,"ancho":1.22,"largo":1.22}'::jsonb, true)
	`, triplayOrigID, triplayHalfID, triplayProdID,
		"triplay:fenolico:1.22x2.44-"+triplayOrigID.String()[:6],
		"triplay:fenolico:1.22x1.22-"+triplayHalfID.String()[:6],
	)
	if err != nil {
		t.Fatalf("error sembrando variantes de triplay: %v", err)
	}

	// 5. Motivo de merma por corte (merma_corte)
	var wasteReasonID uuid.UUID
	err = env.Pool.QueryRow(env.Ctx, `SELECT id FROM movement_reasons WHERE code = 'merma_corte'`).Scan(&wasteReasonID)
	if err != nil {
		t.Fatalf("error obteniendo motivo merma_corte: %v", err)
	}

	return tablon10ID, tablon6ID, tablon4ID, triplayOrigID, triplayHalfID, wasteReasonID
}

// TestCut_SuccessWithoutWaste valida un corte exacto con conservación matemática estricta
// del volumen en pie tablar (10' = 6' + 4'), comprobando actualización de saldos,
// parent_line_id e idempotencia transaccional.
func TestCut_SuccessWithoutWaste(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)
	tablon10ID, tablon6ID, tablon4ID, _, _, _ := setupCutFixtures(t, env)

	// 1. Ingreso de 5 tablones de 10' en Paita
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Paita",
		ReferenceText: "Guía-Corte-Init",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: tablon10ID, Quantity: 5},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ing-cut-01")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("fallo en ingreso: %d", w.Code)
	}

	// 2. Ejecución del Corte: 1 tablón de 10' -> 1 de 6' y 1 de 4' (0 merma)
	cutBody := handlers.RegisterCutRequest{
		WarehouseID:       f.PaitaID,
		OriginalVariantID: &tablon10ID,
		Pieces: []handlers.CutPieceRequest{
			{VariantID: tablon6ID, Quantity: 1},
			{VariantID: tablon4ID, Quantity: 1},
		},
	}
	cutBytes, _ := json.Marshal(cutBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(cutBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cut-exact-01")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("corte sin merma: esperaba 201, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	var cutRes handlers.CutResponse
	if err := json.Unmarshal(w.Body.Bytes(), &cutRes); err != nil {
		t.Fatalf("error decodificando respuesta de corte: %v", err)
	}
	if cutRes.HasWaste {
		t.Fatal("has_waste debe ser false para corte exacto")
	}
	if cutRes.TotalPieces != 2 {
		t.Fatalf("total_pieces: esperaba 2, obtuvo %d", cutRes.TotalPieces)
	}

	// Replay idempotente -> 200 OK con header de replay
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(cutBytes))
	reqReplay.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", "idemp-cut-exact-01")
	wReplay := httptest.NewRecorder()
	env.Router.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != http.StatusOK {
		t.Fatalf("replay corte: esperaba 200, obtuvo %d (%s)", wReplay.Code, wReplay.Body.String())
	}
	if wReplay.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatal("esperaba header X-Idempotent-Replay en replay de corte")
	}

	// Verificar saldos: 10' bajó a 4, 6' subió a 1, 4' subió a 1
	var s10, s6, s4 int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, tablon10ID).Scan(&s10)
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, tablon6ID).Scan(&s6)
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, tablon4ID).Scan(&s4)

	if s10 != 4 || s6 != 1 || s4 != 1 {
		t.Fatalf("saldos incoherentes tras corte: 10'=%d (esp 4), 6'=%d (esp 1), 4'=%d (esp 1)", s10, s6, s4)
	}

	// Verificar parent_line_id en las líneas de movimiento generadas
	var exitLineID uuid.UUID
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT id FROM movement_lines WHERE document_id = $1 AND quantity_delta = -1
	`, cutRes.DocumentID).Scan(&exitLineID)
	if err != nil {
		t.Fatalf("error buscando línea de salida del corte: %v", err)
	}

	var parentLineCount int
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT COUNT(*) FROM movement_lines WHERE document_id = $1 AND parent_line_id = $2
	`, cutRes.DocumentID, exitLineID).Scan(&parentLineCount)
	if err != nil || parentLineCount != 2 {
		t.Fatalf("parent_line_id no fue asignado a las 2 líneas de entrada: count=%d, err=%v", parentLineCount, err)
	}
}

// TestCut_SuccessWithWaste valida que cuando el corte genera merma física,
// el motivo y observación sean obligatorios y se persistan en el documento de movimiento.
func TestCut_SuccessWithWaste(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)
	tablon10ID, tablon6ID, _, _, _, wasteReasonID := setupCutFixtures(t, env)

	// Ingreso de 3 tablones de 10'
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Paita",
		ReferenceText: "Guía-Waste-Init",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: tablon10ID, Quantity: 3},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ing-waste-init")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	// 1. Corte con merma pero SIN motivo -> Rechazo 400 Bad Request
	noReasonBody := handlers.RegisterCutRequest{
		WarehouseID:       f.PaitaID,
		OriginalVariantID: &tablon10ID,
		Pieces: []handlers.CutPieceRequest{
			{VariantID: tablon6ID, Quantity: 1}, // 10' -> 6' (sobran 4' de merma)
		},
	}
	nrBytes, _ := json.Marshal(noReasonBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(nrBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cut-no-waste-reason")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("corte con merma sin motivo: esperaba 400, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// 2. Corte con merma con motivo pero SIN observación obligatoria -> Rechazo 400
	wasteCode := "merma_corte"
	noObsBody := handlers.RegisterCutRequest{
		WarehouseID:       f.PaitaID,
		OriginalVariantID: &tablon10ID,
		WasteReasonCode:   &wasteCode,
		WasteObservation:  "", // Vacío a propósito
		Pieces: []handlers.CutPieceRequest{
			{VariantID: tablon6ID, Quantity: 1},
		},
	}
	noObsBytes, _ := json.Marshal(noObsBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(noObsBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cut-no-waste-obs")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("corte con merma sin observación: esperaba 400, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// 3. Corte con motivo de merma y observación válida -> 201 Created
	obs := "Despunte de 4 pies con nudo muerto en la testa"
	validBody := handlers.RegisterCutRequest{
		WarehouseID:       f.PaitaID,
		OriginalVariantID: &tablon10ID,
		WasteReasonID:     &wasteReasonID,
		WasteObservation:  obs,
		Pieces: []handlers.CutPieceRequest{
			{VariantID: tablon6ID, Quantity: 1},
		},
	}
	vbBytes, _ := json.Marshal(validBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(vbBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cut-valid-waste")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("corte con merma válido: esperaba 201, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	var cutRes handlers.CutResponse
	_ = json.Unmarshal(w.Body.Bytes(), &cutRes)
	if !cutRes.HasWaste {
		t.Fatal("has_waste debe ser true")
	}

	// Verificar registro en movement_documents
	var dbReasonID uuid.UUID
	var dbObs string
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT waste_reason_id, waste_observation
		FROM movement_documents WHERE id = $1
	`, cutRes.DocumentID).Scan(&dbReasonID, &dbObs)
	if err != nil {
		t.Fatalf("error consultando waste en movement_documents: %v", err)
	}
	if dbReasonID != wasteReasonID || dbObs != obs {
		t.Fatalf("datos de merma incorrectos: got reason=%s obs=%s", dbReasonID, dbObs)
	}
}

// TestCut_VolumeExceeded_Rejected valida el rechazo matemático (HTTP 422 cut_volume_exceeded)
// cuando las piezas resultantes superan el volumen de la pieza original.
func TestCut_VolumeExceeded_Rejected(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)
	tablon10ID, tablon6ID, _, _, _, _ := setupCutFixtures(t, env)

	// Ingreso de 1 tablón de 10'
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Paita",
		ReferenceText: "Guía-Exceed-Init",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: tablon10ID, Quantity: 1},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ing-exceed")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	// Intento de cortar 1 tablón de 10' (13.3333 PT) en DOS tablones de 6' (2 x 8.0000 = 16.0000 PT)
	excessBody := handlers.RegisterCutRequest{
		WarehouseID:       f.PaitaID,
		OriginalVariantID: &tablon10ID,
		Pieces: []handlers.CutPieceRequest{
			{VariantID: tablon6ID, Quantity: 2},
		},
	}
	exBytes, _ := json.Marshal(excessBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(exBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cut-excess")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("corte con exceso de volumen: esperaba 422, obtuvo %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "cut_volume_exceeded") {
		t.Fatalf("código de error esperado 'cut_volume_exceeded' no encontrado: %s", w.Body.String())
	}

	// Saldo original no debe haber cambiado (sigue siendo 1)
	var s10 int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, tablon10ID).Scan(&s10)
	if s10 != 1 {
		t.Fatalf("el saldo no debe alterarse tras rechazo: got %d, want 1", s10)
	}
}

// TestCut_TriplayAreaValidation valida la conservación del área en metros cuadrados (m2) para triplay.
func TestCut_TriplayAreaValidation(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)
	_, _, _, triplayOrigID, triplayHalfID, _ := setupCutFixtures(t, env)

	// Ingreso de 2 planchas de triplay entero (1.22 x 2.44)
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Distribuidora Tableros",
		ReferenceText: "Guía-Triplay-Init",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: triplayOrigID, Quantity: 2},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ing-triplay")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	// 1. Corte exacto: 1 plancha entera (1.22 x 2.44 = 2.9768 m2) -> 2 medios tableros (2 x 1.4884 = 2.9768 m2)
	cutBody := handlers.RegisterCutRequest{
		WarehouseID:       f.PaitaID,
		OriginalVariantID: &triplayOrigID,
		Pieces: []handlers.CutPieceRequest{
			{VariantID: triplayHalfID, Quantity: 2},
		},
	}
	cutBytes, _ := json.Marshal(cutBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(cutBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cut-triplay-exact")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("corte triplay exacto: esperaba 201, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// 2. Intento de corte con 3 medios tableros -> Supera el área -> 422 Unprocessable Entity
	exceedBody := handlers.RegisterCutRequest{
		WarehouseID:       f.PaitaID,
		OriginalVariantID: &triplayOrigID,
		Pieces: []handlers.CutPieceRequest{
			{VariantID: triplayHalfID, Quantity: 3},
		},
	}
	exBytes, _ := json.Marshal(exceedBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/cuts", bytes.NewReader(exBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cut-triplay-exceed")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("corte triplay exceso de área: esperaba 422, obtuvo %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "cut_volume_exceeded") {
		t.Fatalf("código de error esperado 'cut_volume_exceeded' no encontrado: %s", w.Body.String())
	}
}
