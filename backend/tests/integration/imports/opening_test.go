package imports_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	inventoryhandlers "maderera/backend/internal/inventory/handlers"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

type importFixtures struct {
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
	VariantKey     string
}

func setupImportFixtures(t *testing.T, env *testhelper.TestEnv) importFixtures {
	t.Helper()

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

	var prodID uuid.UUID
	var prodType string
	err = env.Pool.QueryRow(env.Ctx, "SELECT id, product_type_id FROM products LIMIT 1").Scan(&prodID, &prodType)
	if err != nil {
		t.Fatalf("error obteniendo producto base: %v", err)
	}

	variantID := uuid.New()
	key := "tablon:tornillo:2:8:10:" + variantID.String()[:8]
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes)
		VALUES ($1, $2, $3, $4, '{"especie":"tornillo", "espesor":2, "ancho":8, "largo":10}'::jsonb)
	`, variantID, prodID, prodType, key)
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

	ownerID, ownerTok := createToken(fmt.Sprintf("owner_%s@maderera.pe", uuid.New().String()[:6]), "dueño", []uuid.UUID{paitaID, talaraID})
	adminID, adminTok := createToken(fmt.Sprintf("admin_%s@maderera.pe", uuid.New().String()[:6]), "administrativo", []uuid.UUID{paitaID})
	ventasID, ventasTok := createToken(fmt.Sprintf("ventas_%s@maderera.pe", uuid.New().String()[:6]), "ventas", []uuid.UUID{paitaID})
	encargadoID, encargadoTok := createToken(fmt.Sprintf("enc_%s@maderera.pe", uuid.New().String()[:6]), "encargado_almacen", []uuid.UUID{paitaID})

	return importFixtures{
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
		VariantKey:     key,
	}
}

func createMultipartUpload(fieldName, fileName, content, warehouseID, businessDate string) (*bytes.Buffer, string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile(fieldName, fileName)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write([]byte(content)); err != nil {
		return nil, "", err
	}

	if warehouseID != "" {
		_ = writer.WriteField("warehouse_id", warehouseID)
	}
	if businessDate != "" {
		_ = writer.WriteField("business_date", businessDate)
	}

	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return body, writer.FormDataContentType(), nil
}

func TestImports_FullCycle_Preview_Confirm_And_PendingCosts(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupImportFixtures(t, env)

	// Crear una variante adicional con costo nulo para verificar pending-costs de aperturas
	var prodID uuid.UUID
	var prodType string
	_ = env.Pool.QueryRow(env.Ctx, "SELECT id, product_type_id FROM products LIMIT 1").Scan(&prodID, &prodType)
	varNoCostID := uuid.New()
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, canonical_key, attributes)
		VALUES ($1, $2, $3, $4, '{"especie":"cedro", "espesor":2, "ancho":6, "largo":12}'::jsonb)
	`, varNoCostID, prodID, prodType, "tablon:cedro:2:6:12:"+varNoCostID.String()[:8])

	// 1. Subir archivo CSV con 2 filas: 1 con costo y 1 sin costo
	csvContent := fmt.Sprintf(`tipo_producto,especie,espesor,ancho,largo,cantidad,costo_unitario
tablon,tornillo,2,8,10,50,8.5000
tablon,cedro,2,6,12,30,
`)
	body, contentType, err := createMultipartUpload("file", "apertura_paita.csv", csvContent, f.PaitaID.String(), time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatalf("error creando multipart form: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/imports/batches", body)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated && w.Code != http.StatusOK {
		t.Fatalf("subida de lote apertura: esperaba 200/201, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	var uploadEnvelope struct {
		Data struct {
			BatchID   uuid.UUID `json:"batch_id"`
			Status    string    `json:"status"`
			TotalRows int       `json:"total_rows"`
			ValidRows int       `json:"valid_rows"`
			ErrorRows int       `json:"error_rows"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &uploadEnvelope); err != nil {
		t.Fatalf("error decodificando respuesta de subida: %v", err)
	}
	uploadRes := uploadEnvelope.Data

	if uploadRes.Status != "vista_previa" {
		t.Fatalf("status del lote esperado 'vista_previa', obtuvo '%s'", uploadRes.Status)
	}
	if uploadRes.ValidRows != 2 || uploadRes.ErrorRows != 0 {
		t.Fatalf("esperaba 2 validas y 0 errores, obtuvo valid=%d error=%d", uploadRes.ValidRows, uploadRes.ErrorRows)
	}

	batchID := uploadRes.BatchID

	// 2. Confirmar lote
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/imports/batches/%s/confirm", batchID), bytes.NewReader([]byte("{}")))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-confirm-batch-"+batchID.String())
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("confirmacion de lote apertura: esperaba 200, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	// 3. Verificar estado en base de datos
	var batchStatus string
	var movementDocID *uuid.UUID
	err = env.Pool.QueryRow(env.Ctx, `SELECT status, movement_document_id FROM import_batches WHERE id = $1`, batchID).Scan(&batchStatus, &movementDocID)
	if err != nil {
		t.Fatalf("error consultando lote confirmado en BD: %v", err)
	}
	if batchStatus != "confirmado" {
		t.Errorf("status del lote en BD esperado 'confirmado', obtuvo '%s'", batchStatus)
	}
	if movementDocID == nil {
		t.Fatalf("movement_document_id no debe ser nil en lote confirmado")
	}

	// Verificar filas del lote actualizadas a 'importada'
	var importedRowCount int
	err = env.Pool.QueryRow(env.Ctx, `SELECT count(*) FROM import_batch_rows WHERE batch_id = $1 AND status = 'importada'`, batchID).Scan(&importedRowCount)
	if err != nil {
		t.Fatalf("error consultando filas importadas: %v", err)
	}
	if importedRowCount != 2 {
		t.Errorf("filas importadas esperadas 2, obtuvo %d", importedRowCount)
	}

	// 4. Verificar saldos de stock actualizados
	var stockQty int
	err = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, f.VariantID).Scan(&stockQty)
	if err != nil {
		t.Fatalf("error consultando saldo de stock variante tornillo: %v", err)
	}
	if stockQty != 50 {
		t.Errorf("stock esperado 50, obtuvo %d", stockQty)
	}

	// 5. Verificar Costos Pendientes de Apertura:
	// La fila de cedro sin costo debe aparecer en /api/v1/inventory/openings/pending-costs
	// Y NO debe aparecer en /api/v1/inventory/pending-costs (que es exclusivo para ingresos)
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/inventory/openings/pending-costs?warehouse_id=%s", f.PaitaID), nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("get openings pending costs: esperaba 200, obtuvo %d", w.Code)
	}
	var openingCostsRes inventoryhandlers.ListPendingCostsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &openingCostsRes)
	foundNoCost := false
	for _, oc := range openingCostsRes.Items {
		if oc.VariantID == varNoCostID {
			foundNoCost = true
			break
		}
	}
	if !foundNoCost {
		t.Errorf("se esperaba encontrar la linea de apertura sin costo en /inventory/openings/pending-costs")
	}

	// Verificar que NO está en /api/v1/inventory/pending-costs
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/inventory/pending-costs?warehouse_id=%s", f.PaitaID), nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("get regular pending costs: esperaba 200, obtuvo %d", w.Code)
	}
	var regCostsRes inventoryhandlers.ListPendingCostsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &regCostsRes)
	for _, rc := range regCostsRes.Items {
		if rc.VariantID == varNoCostID {
			t.Errorf("la linea de apertura sin costo NO debe aparecer en /inventory/pending-costs de ingresos corrientes")
		}
	}

	// 6. Intentar reabrir la misma variante en la misma sede -> opening_already_exists
	dupCSV := fmt.Sprintf(`tipo_producto,especie,espesor,ancho,largo,cantidad,costo_unitario
tablon,tornillo,2,8,10,20,9.0000
`)
	body, contentType, _ = createMultipartUpload("file", "apertura_duplicada.csv", dupCSV, f.PaitaID.String(), time.Now().Format("2006-01-02"))
	req = httptest.NewRequest(http.MethodPost, "/api/v1/imports/batches", body)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", contentType)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	var dupEnvelope struct {
		Data struct {
			Status    string `json:"status"`
			ErrorRows int    `json:"error_rows"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &dupEnvelope)
	dupRes := dupEnvelope.Data

	if dupRes.Status != "fallido" {
		t.Errorf("reapertura de variante existente debe resultar en status 'fallido', obtuvo: '%s'", dupRes.Status)
	}
	if dupRes.ErrorRows != 1 {
		t.Errorf("se esperaba 1 fila de error por apertura duplicada, obtuvo %d", dupRes.ErrorRows)
	}
}

func TestImports_RBAC_Restrictions(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupImportFixtures(t, env)

	csvContent := `tipo_producto,especie,espesor,ancho,largo,cantidad,costo_unitario
tablon,tornillo,2,8,10,10,8.0000
`
	// 1. Ventas intenta subir lote -> 403 Forbidden
	body, contentType, _ := createMultipartUpload("file", "apertura.csv", csvContent, f.PaitaID.String(), time.Now().Format("2006-01-02"))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/imports/batches", body)
	req.Header.Set("Authorization", "Bearer "+f.VentasToken)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("ventas subiendo lote: esperaba 403, obtuvo %d", w.Code)
	}

	// 2. Encargado intenta subir lote -> 403 Forbidden
	body, contentType, _ = createMultipartUpload("file", "apertura.csv", csvContent, f.PaitaID.String(), time.Now().Format("2006-01-02"))
	req = httptest.NewRequest(http.MethodPost, "/api/v1/imports/batches", body)
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", contentType)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("encargado subiendo lote: esperaba 403, obtuvo %d", w.Code)
	}
}
