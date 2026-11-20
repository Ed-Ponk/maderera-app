package inventory_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"maderera/backend/internal/inventory/handlers"
	"maderera/backend/tests/integration/testhelper"
)

func TestInventoryAPI_UnregularizedStock(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// TalaraID tiene allow_negative_stock = true configurado en setupAPIUserFixtures.
	// 1. Registrar una salida sin stock previo en Talara para generar saldo negativo (-8)
	exitReq := handlers.RegisterExitRequest{
		WarehouseID:   f.TalaraID,
		ReasonCode:    "venta_mostrador",
		ReferenceText: "Guía-TAL-NEG-01",
		Observations:  "Salida de contingencia con stock negativo permitido",
		Lines: []handlers.ExitLineItemRequest{
			{VariantID: f.VariantID, Quantity: 8},
		},
	}
	exitBytes, _ := json.Marshal(exitReq)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/exit", bytes.NewReader(exitBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-exit-unreg-test")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("error registrando salida negativa en Talara: %d (body: %s)", w.Code, w.Body.String())
	}

	// 2. RBAC en GET /api/v1/inventory/unregularized
	// 2.1 Ventas -> 403 Forbidden
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/unregularized", nil)
	req.Header.Set("Authorization", "Bearer "+f.VentasToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("GET unregularized con ventas: esperaba 403, obtuvo %d", w.Code)
	}

	// 2.2 Encargado de almacén -> 403 Forbidden
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/unregularized", nil)
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("GET unregularized con encargado: esperaba 403, obtuvo %d", w.Code)
	}

	// 2.3 Dueño -> 200 OK con el ítem negativo
	req = httptest.NewRequest(http.MethodGet, "/api/v1/inventory/unregularized", nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET unregularized con dueño: esperaba 200, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	var listRes handlers.ListUnregularizedResponse
	if err := json.Unmarshal(w.Body.Bytes(), &listRes); err != nil {
		t.Fatalf("error deserializando ListUnregularizedResponse: %v", err)
	}

	found := false
	for _, it := range listRes.Items {
		if it.WarehouseID == f.TalaraID && it.VariantID == f.VariantID {
			found = true
			if it.CurrentStock != -8 {
				t.Fatalf("esperaba current_stock = -8, obtuvo %d", it.CurrentStock)
			}
			if it.LastObservations == nil || *it.LastObservations != "Salida de contingencia con stock negativo permitido" {
				t.Fatalf("observación inesperada: %v", it.LastObservations)
			}
		}
	}
	if !found {
		t.Fatalf("la partida negativa de Talara no se encontró en la lista de no regularizados: %+v", listRes.Items)
	}

	// 2.4 Filtrado por sede específica: Paita (sin saldos negativos) -> debe retornar 0 ítems
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/inventory/unregularized?warehouse_id=%s", f.PaitaID), nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET unregularized filtrando por Paita: esperaba 200, obtuvo %d", w.Code)
	}
	var paitaRes handlers.ListUnregularizedResponse
	_ = json.Unmarshal(w.Body.Bytes(), &paitaRes)
	if len(paitaRes.Items) != 0 {
		t.Fatalf("Paita no debe tener partidas por regularizar, obtuvo %d", len(paitaRes.Items))
	}

	// 2.5 Administrativo con alcance a Talara -> 200 OK
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/inventory/unregularized?warehouse_id=%s", f.TalaraID), nil)
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("GET unregularized administrativo Talara: esperaba 200, obtuvo %d", w.Code)
	}
}
