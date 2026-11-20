package inventory_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/handlers"
	"maderera/backend/tests/integration/testhelper"
)

func TestInventoryAPI_CostLifecycle_And_PendingCosts(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// -------------------------------------------------------------------------
	// 1. Ingreso por Encargado de Almacén SIN costo -> 201 Created
	// -------------------------------------------------------------------------
	encargadoIngressBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Central",
		ReferenceText: "Guía-ENC-001",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 50, UnitCost: nil},
		},
	}
	encBytes, _ := json.Marshal(encargadoIngressBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(encBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-encargado-ingress-no-cost")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("ingreso por encargado sin costo: esperaba 201, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}
	var encRes handlers.MovementResponse
	_ = json.Unmarshal(w.Body.Bytes(), &encRes)
	docIDEncargado := encRes.DocumentID

	// Obtener el line_id del ingreso del encargado
	var lineIDEncargado uuid.UUID
	err := env.Pool.QueryRow(env.Ctx, `SELECT id FROM movement_lines WHERE document_id = $1 LIMIT 1`, docIDEncargado).Scan(&lineIDEncargado)
	if err != nil {
		t.Fatalf("error obteniendo line_id de ingreso encargado: %v", err)
	}

	// -------------------------------------------------------------------------
	// 2. Ingreso por Encargado de Almacén CON costo -> 422 Unprocessable Entity (unit_cost_not_allowed)
	// -------------------------------------------------------------------------
	costAttempt := "12.5000"
	encargadoCostForbiddenBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Central",
		ReferenceText: "Guía-ENC-002",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 20, UnitCost: &costAttempt},
		},
	}
	encForbiddenBytes, _ := json.Marshal(encargadoCostForbiddenBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(encForbiddenBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-encargado-ingress-with-cost")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("ingreso por encargado con costo: esperaba 422 Unprocessable Entity, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "unit_cost_not_allowed") {
		t.Fatalf("código esperado unit_cost_not_allowed no encontrado en body 422: %s", w.Body.String())
	}

	var rejectedDocCount int
	err = env.Pool.QueryRow(env.Ctx, "SELECT COUNT(*) FROM movement_documents WHERE reference_text = 'Guía Rechazo Encargado'").Scan(&rejectedDocCount)
	if err != nil {
		t.Fatalf("error consultando documentos tras rechazo 422: %v", err)
	}
	if rejectedDocCount != 0 {
		t.Fatalf("se encontró documento persistido tras rechazo 422: count = %d", rejectedDocCount)
	}

	// -------------------------------------------------------------------------
	// 3. Ingreso por Dueño CON costo válido -> 201 Created (no debe quedar pendiente)
	// -------------------------------------------------------------------------
	ownerCost := "25.0000"
	ownerIngressWithCostBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Maderera del Norte SAC",
		ReferenceText: "Factura-OWNER-001",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 30, UnitCost: &ownerCost},
		},
	}
	ownerCostBytes, _ := json.Marshal(ownerIngressWithCostBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ownerCostBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-owner-ingress-with-cost")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("ingreso por dueño con costo: esperaba 201, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}
	var ownerWithCostRes handlers.MovementResponse
	_ = json.Unmarshal(w.Body.Bytes(), &ownerWithCostRes)

	// Verificar en base de datos que se haya creado la fila en movement_line_costs
	var costCount int
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT COUNT(*)
		FROM movement_line_costs mlc
		JOIN movement_lines ml ON ml.id = mlc.line_id
		WHERE ml.document_id = $1
	`, ownerWithCostRes.DocumentID).Scan(&costCount)
	if err != nil || costCount != 1 {
		t.Fatalf("esperaba 1 fila en movement_line_costs para el ingreso del dueño, obtuvo %d (err: %v)", costCount, err)
	}

	// -------------------------------------------------------------------------
	// 4. Ingreso por Dueño SIN costo -> 201 Created (queda pendiente)
	// -------------------------------------------------------------------------
	ownerIngressNoCostBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Maderera del Norte SAC",
		ReferenceText: "Factura-OWNER-NOCOST",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 15, UnitCost: nil},
		},
	}
	ownerNoCostBytes, _ := json.Marshal(ownerIngressNoCostBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ownerNoCostBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-owner-ingress-no-cost")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("ingreso por dueño sin costo: esperaba 201, obtuvo %d", w.Code)
	}
	var ownerNoCostRes handlers.MovementResponse
	_ = json.Unmarshal(w.Body.Bytes(), &ownerNoCostRes)

	var lineIDOwnerNoCost uuid.UUID
	err = env.Pool.QueryRow(env.Ctx, `SELECT id FROM movement_lines WHERE document_id = $1 LIMIT 1`, ownerNoCostRes.DocumentID).Scan(&lineIDOwnerNoCost)
	if err != nil {
		t.Fatalf("error obteniendo line_id de ingreso dueño sin costo: %v", err)
	}

	// -------------------------------------------------------------------------
	// 5. GET /api/v1/inventory/pending-costs: RBAC
	// -------------------------------------------------------------------------
	// 5.1 Ventas -> 403 Forbidden
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/pending-costs", nil)
	req.Header.Set("Authorization", "Bearer "+f.VentasToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("GET pending-costs con ventas: esperaba 403, obtuvo %d", w.Code)
	}

	// 5.2 Encargado -> 403 Forbidden
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/pending-costs", nil)
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("GET pending-costs con encargado: esperaba 403, obtuvo %d", w.Code)
	}

	// 5.3 Dueño -> 200 OK (debe ver las 2 líneas pendientes: lineIDEncargado y lineIDOwnerNoCost)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/pending-costs", nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET pending-costs con dueño: esperaba 200, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}
	var pendingRes handlers.ListPendingCostsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &pendingRes); err != nil {
		t.Fatalf("error deserializando pending-costs: %v", err)
	}
	if len(pendingRes.Items) < 2 {
		t.Fatalf("esperaba al menos 2 líneas pendientes, obtuvo %d", len(pendingRes.Items))
	}

	foundEnc := false
	foundOwner := false
	for _, it := range pendingRes.Items {
		if it.LineID == lineIDEncargado {
			foundEnc = true
		}
		if it.LineID == lineIDOwnerNoCost {
			foundOwner = true
		}
	}
	if !foundEnc || !foundOwner {
		t.Fatalf("las líneas pendientes no contienen los IDs esperados: foundEnc=%v, foundOwner=%v", foundEnc, foundOwner)
	}

	// 5.4 Paginación por cursor
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/pending-costs?limit=1", nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET pending-costs limit=1: esperaba 200, obtuvo %d", w.Code)
	}
	var page1 handlers.ListPendingCostsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &page1)
	if len(page1.Items) != 1 || page1.NextCursor == nil {
		t.Fatalf("esperaba 1 item y next_cursor no nulo, obtuvo items=%d, next_cursor=%v", len(page1.Items), page1.NextCursor)
	}

	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/inventory/pending-costs?limit=1&cursor=%d", *page1.NextCursor), nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET pending-costs page 2: esperaba 200, obtuvo %d", w.Code)
	}
	var page2 handlers.ListPendingCostsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &page2)
	if len(page2.Items) != 1 {
		t.Fatalf("esperaba 1 item en pagina 2, obtuvo %d", len(page2.Items))
	}
	if page2.Items[0].LineID == page1.Items[0].LineID {
		t.Fatalf("la pagina 2 retorno el mismo item que la pagina 1 (%s)", page2.Items[0].LineID)
	}

	// -------------------------------------------------------------------------
	// 6. POST /api/v1/inventory/movement-lines/{line_id}/cost
	// -------------------------------------------------------------------------
	// 6.1 Encargado de Almacén intenta costear -> 403 Forbidden
	costBody := handlers.CompleteCostRequest{UnitCost: "18.7500"}
	costReqBytes, _ := json.Marshal(costBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/inventory/movement-lines/%s/cost", lineIDEncargado), bytes.NewReader(costReqBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-complete-cost-encargado")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("POST cost con encargado: esperaba 403, obtuvo %d", w.Code)
	}

	// 6.2 Administrativo completa costo exitosamente -> 200 OK
	idempCostKey := "idemp-complete-cost-admin-01"
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/inventory/movement-lines/%s/cost", lineIDEncargado), bytes.NewReader(costReqBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempCostKey)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("POST cost con admin: esperaba 200, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}
	var completeRes handlers.CompleteCostResponse
	if err := json.Unmarshal(w.Body.Bytes(), &completeRes); err != nil {
		t.Fatalf("error deserializando CompleteCostResponse: %v", err)
	}
	if completeRes.LineID != lineIDEncargado || completeRes.UnitCost != "18.7500" {
		t.Fatalf("respuesta de costeo inesperada: %+v", completeRes)
	}

	// 6.3 Replay idempotente -> 200 OK con header X-Idempotent-Replay: true
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/inventory/movement-lines/%s/cost", lineIDEncargado), bytes.NewReader(costReqBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempCostKey)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("replay de costeo: esperaba 200, obtuvo %d", w.Code)
	}
	if w.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatal("esperaba header X-Idempotent-Replay: true en replay de costeo")
	}

	// 6.4 Mismo Idempotency-Key con distinto unit_cost -> 409 Conflict
	diffCostBody := handlers.CompleteCostRequest{UnitCost: "19.9900"}
	diffCostBytes, _ := json.Marshal(diffCostBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/inventory/movement-lines/%s/cost", lineIDEncargado), bytes.NewReader(diffCostBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempCostKey)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("mismo idempotency-key con distinto costo: esperaba 409, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	// 6.5 Segundo costeo con diferente Idempotency-Key -> 409 Conflict (ErrCostAlreadySet)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/inventory/movement-lines/%s/cost", lineIDEncargado), bytes.NewReader(diffCostBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-complete-cost-second-attempt")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("segundo costeo de la misma linea: esperaba 409, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	// 6.6 Verificación estricta en base de datos de audit_log
	var auditAction, entityType string
	var oldData, newData []byte
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT action, entity_type, old_data, new_data
		FROM audit_log
		WHERE entity_id = $1 AND action = 'inventory.cost_completed'
		ORDER BY created_at DESC LIMIT 1
	`, lineIDEncargado.String()).Scan(&auditAction, &entityType, &oldData, &newData)
	if err != nil {
		t.Fatalf("error consultando audit_log para cost_completed: %v", err)
	}
	if oldData != nil {
		t.Fatalf("esperaba old_data = NULL estricto en audit_log, obtuvo: %s", string(oldData))
	}
	var newAuditMap map[string]any
	if err := json.Unmarshal(newData, &newAuditMap); err != nil {
		t.Fatalf("error deserializando new_data de audit_log: %v", err)
	}
	if newAuditMap["unit_cost"] != "18.7500" {
		t.Fatalf("new_data no contiene unit_cost 18.7500: %+v", newAuditMap)
	}

	// 6.7 Rechazo de costeo sobre líneas que no son de ingreso (ej. salida) -> 422 cost_not_completable
	exitBody := handlers.RegisterExitRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "venta_mostrador",
		ReferenceText: "Boleta-001",
		Lines: []handlers.ExitLineItemRequest{
			{VariantID: f.VariantID, Quantity: 5},
		},
	}
	exitBytes, _ := json.Marshal(exitBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/exit", bytes.NewReader(exitBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-exit-for-cost-test")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("error registrando salida: %d", w.Code)
	}
	var exitRes handlers.MovementResponse
	_ = json.Unmarshal(w.Body.Bytes(), &exitRes)

	var exitLineID uuid.UUID
	_ = env.Pool.QueryRow(env.Ctx, `SELECT id FROM movement_lines WHERE document_id = $1 LIMIT 1`, exitRes.DocumentID).Scan(&exitLineID)

	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/inventory/movement-lines/%s/cost", exitLineID), bytes.NewReader(costReqBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cost-exit-line")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("costeo de linea de salida: esperaba 422, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "cost_not_completable") {
		t.Fatalf("mensaje o codigo esperado no encontrado: %s", w.Body.String())
	}

	// -------------------------------------------------------------------------
	// 7. Exclusión de ingresos revertidos de pending-costs y rechazo de costeo
	// -------------------------------------------------------------------------
	// Revertir el documento ownerNoCostRes
	revBody := handlers.RegisterReversalRequest{
		DocumentID:   ownerNoCostRes.DocumentID,
		ReasonCode:   "anulacion_error",
		Observations: "Anulación por prueba de exclusión de pendientes",
	}
	revBytes, _ := json.Marshal(revBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/reversals", bytes.NewReader(revBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-reversal-pending-test")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("error registrando reversión: %d (body: %s)", w.Code, w.Body.String())
	}

	// Consultar pending-costs: lineIDOwnerNoCost ya NO debe aparecer
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/pending-costs", nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	var pendingAfterReversal handlers.ListPendingCostsResponse
	_ = json.Unmarshal(w.Body.Bytes(), &pendingAfterReversal)
	for _, it := range pendingAfterReversal.Items {
		if it.LineID == lineIDOwnerNoCost {
			t.Fatalf("lineIDOwnerNoCost de ingreso revertido NO debe figurar en pending-costs: %s", lineIDOwnerNoCost)
		}
	}

	// Intentar costear la línea del documento revertido -> 422 cost_not_completable
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/inventory/movement-lines/%s/cost", lineIDOwnerNoCost), bytes.NewReader(costReqBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cost-reversed-line")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("costeo de linea revertida: esperaba 422, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "cost_not_completable") {
		t.Fatalf("mensaje o codigo esperado no encontrado: %s", w.Body.String())
	}

	// -------------------------------------------------------------------------
	// 8. Fuga Cero / Confidencialidad de Costos hacia Ventas y Encargado
	// -------------------------------------------------------------------------
	tokensToTest := []struct {
		name  string
		token string
	}{
		{"Ventas", f.VentasToken},
		{"Encargado", f.EncargadoToken},
	}

	endpoints := []string{
		fmt.Sprintf("/api/v1/inventory/stock?warehouse_id=%s", f.PaitaID),
		"/api/v1/inventory/stock/consolidated",
		fmt.Sprintf("/api/v1/inventory/kardex?warehouse_id=%s&variant_id=%s", f.PaitaID, f.VariantID),
	}

	for _, user := range tokensToTest {
		for _, ep := range endpoints {
			req = httptest.NewRequest(http.MethodGet, ep, nil)
			req.Header.Set("Authorization", "Bearer "+user.token)
			w = httptest.NewRecorder()
			env.Router.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("consulta a %s con %s fallo con codigo %d: %s", ep, user.name, w.Code, w.Body.String())
			}

			rawBody := strings.ToLower(w.Body.String())
			if strings.Contains(rawBody, `"unit_cost"`) || strings.Contains(rawBody, `"cost"`) {
				t.Fatalf("fuga de confidencialidad detectada: respuesta de %s para %s contiene claves de costo: %s", ep, user.name, rawBody)
			}
		}
	}
}
