package inventory_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/handlers"
	"maderera/backend/internal/inventory/usecases"
	"maderera/backend/tests/integration/testhelper"
)

// TestTransfer_DispatchAndReceive_HappyPath valida el ciclo completo de despacho y recepción sin diferencias,
// incluyendo la idempotencia estricta en ambas fases.
func TestTransfer_DispatchAndReceive_HappyPath(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// 1. Iniciar con saldo en Paita mediante ingreso previo (50 unidades)
	ingressBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Central",
		ReferenceText: "Guía-Trans-01",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 50},
		},
	}
	ingBytes, _ := json.Marshal(ingressBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ingress-trans-happy")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("fallo al crear saldo inicial en Paita: %d (%s)", w.Code, w.Body.String())
	}

	// 2. Despacho de Transferencia: Paita -> Talara (20 unidades)
	dispatchBody := handlers.DispatchTransferRequest{
		OriginWarehouseID:      f.PaitaID,
		DestinationWarehouseID: f.TalaraID,
		Lines: []handlers.DispatchTransferLineRequest{
			{VariantID: f.VariantID, Quantity: 20},
		},
	}
	dispBytes, _ := json.Marshal(dispatchBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/transfers", bytes.NewReader(dispBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-transfer-dispatch-01")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("despacho de transferencia: esperaba 201, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	var dispRes usecases.DispatchTransferResult
	if err := json.Unmarshal(w.Body.Bytes(), &dispRes); err != nil {
		t.Fatalf("error decodificando respuesta de despacho: %v", err)
	}
	transferID := dispRes.TransferID
	if transferID == uuid.Nil {
		t.Fatal("transferID no debe ser nulo")
	}

	// Replay de despacho con misma Idempotency-Key -> 200 OK
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/transfers", bytes.NewReader(dispBytes))
	reqReplay.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", "idemp-transfer-dispatch-01")
	wReplay := httptest.NewRecorder()
	env.Router.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != http.StatusOK {
		t.Fatalf("replay de despacho: esperaba 200, obtuvo %d (%s)", wReplay.Code, wReplay.Body.String())
	}
	if wReplay.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatal("cabecera X-Idempotent-Replay esperada en replay de despacho")
	}

	// Verificar saldo en origen (Paita bajó de 50 a 30) y destino (Talara sigue en 0)
	var stockPaita, stockTalara int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, f.VariantID).Scan(&stockPaita)
	_ = env.Pool.QueryRow(env.Ctx, `SELECT COALESCE(current_stock, 0) FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.TalaraID, f.VariantID).Scan(&stockTalara)
	if stockPaita != 30 {
		t.Fatalf("saldo Paita tras despacho: esperaba 30, obtuvo %d", stockPaita)
	}
	if stockTalara != 0 {
		t.Fatalf("saldo Talara tras despacho: esperaba 0, obtuvo %d", stockTalara)
	}

	// 3. Recepción en Talara (20 recibidas sin diferencia)
	receiveBody := handlers.ReceiveTransferRequest{
		Lines: []handlers.ReceiveTransferLineRequest{
			{
				VariantID:        &f.VariantID,
				QuantityReceived: 20,
			},
		},
	}
	recBytes, _ := json.Marshal(receiveBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/receive", transferID), bytes.NewReader(recBytes))
	req.Header.Set("Authorization", "Bearer "+f.VentasToken) // Ventas de Talara puede recibir
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-transfer-receive-01")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("recepción de transferencia: esperaba 200, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// Replay de recepción con misma Idempotency-Key -> 200 OK con header de replay
	reqReplay = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/receive", transferID), bytes.NewReader(recBytes))
	reqReplay.Header.Set("Authorization", "Bearer "+f.VentasToken)
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", "idemp-transfer-receive-01")
	wReplay = httptest.NewRecorder()
	env.Router.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != http.StatusOK {
		t.Fatalf("replay de recepción: esperaba 200, obtuvo %d (%s)", wReplay.Code, wReplay.Body.String())
	}

	// Verificar saldo final en Talara (debe ser 20)
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.TalaraID, f.VariantID).Scan(&stockTalara)
	if stockTalara != 20 {
		t.Fatalf("saldo Talara tras recepción: esperaba 20, obtuvo %d", stockTalara)
	}

	// Verificar estado de la transferencia
	var status string
	_ = env.Pool.QueryRow(env.Ctx, `SELECT status FROM transfers WHERE id = $1`, transferID).Scan(&status)
	if status != "recibida" {
		t.Fatalf("estado de transferencia: esperaba 'recibida', obtuvo %s", status)
	}
}

// TestTransfer_ReceiveWithDifferences_DamageAndMissing valida el reporte estricto de faltantes y dañados,
// comprobando los CHECKs de base de datos y validaciones de dominio.
func TestTransfer_ReceiveWithDifferences_DamageAndMissing(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Crear saldo en Paita
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Central",
		ReferenceText: "Guía-Trans-Diff",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 50},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ingress-trans-diff")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("fallo al crear saldo: %d", w.Code)
	}

	// Despacho de 15 piezas
	dispBody := handlers.DispatchTransferRequest{
		OriginWarehouseID:      f.PaitaID,
		DestinationWarehouseID: f.TalaraID,
		Lines: []handlers.DispatchTransferLineRequest{
			{VariantID: f.VariantID, Quantity: 15},
		},
	}
	dispBytes, _ := json.Marshal(dispBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/transfers", bytes.NewReader(dispBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-dispatch-trans-diff")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("fallo en despacho: %d (%s)", w.Code, w.Body.String())
	}
	var dispRes usecases.DispatchTransferResult
	_ = json.Unmarshal(w.Body.Bytes(), &dispRes)
	transferID := dispRes.TransferID

	// 1. Intento de recibir menos SIN motivo de diferencia -> Rechazo 400 (invalid_input)
	missingReasonBody := handlers.ReceiveTransferRequest{
		Lines: []handlers.ReceiveTransferLineRequest{
			{
				VariantID:        &f.VariantID,
				QuantityReceived: 12, // Despachado 15, recibido 12, sin motivo
			},
		},
	}
	mrBytes, _ := json.Marshal(missingReasonBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/receive", transferID), bytes.NewReader(mrBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-rec-no-reason")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("recibo incompleto sin motivo: esperaba 400, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// 2. Intento de recibir con motivo inválido ("otro") -> Rechazo 400
	invalidReason := "otro"
	invalidReasonBody := handlers.ReceiveTransferRequest{
		Lines: []handlers.ReceiveTransferLineRequest{
			{
				VariantID:        &f.VariantID,
				QuantityReceived: 12,
				DifferenceReason: &invalidReason,
			},
		},
	}
	irBytes, _ := json.Marshal(invalidReasonBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/receive", transferID), bytes.NewReader(irBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-rec-invalid-reason")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("recibo con motivo inválido: esperaba 400, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// 3. Recepción válida con motivo "danado" y observación -> 200 OK
	validReason := "danado"
	obs := "3 piezas con fisura por transporte"
	validReceiveBody := handlers.ReceiveTransferRequest{
		Lines: []handlers.ReceiveTransferLineRequest{
			{
				VariantID:             &f.VariantID,
				QuantityReceived:      12,
				DifferenceReason:      &validReason,
				DifferenceObservation: obs,
			},
		},
	}
	vrBytes, _ := json.Marshal(validReceiveBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/receive", transferID), bytes.NewReader(vrBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-rec-valid-danado")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("recepción con daño: esperaba 200, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// Verificar que en destino (Talara) solo ingresaron las 12 recibidas
	var stockTalara int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.TalaraID, f.VariantID).Scan(&stockTalara)
	if stockTalara != 12 {
		t.Fatalf("saldo Talara tras recibir 12: esperaba 12, obtuvo %d", stockTalara)
	}

	// Verificar registro en transfer_lines
	var diffReasonDB, diffObsDB string
	var qtyRecDB int
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT quantity_received, difference_reason, difference_observation
		FROM transfer_lines WHERE transfer_id = $1 AND variant_id = $2
	`, transferID, f.VariantID).Scan(&qtyRecDB, &diffReasonDB, &diffObsDB)
	if err != nil {
		t.Fatalf("error consultando transfer_lines: %v", err)
	}
	if qtyRecDB != 12 || diffReasonDB != "danado" || diffObsDB != obs {
		t.Fatalf("datos de transfer_lines no coinciden: got qty=%d, reason=%s, obs=%s", qtyRecDB, diffReasonDB, diffObsDB)
	}
}

// TestTransfer_Cancel_HappyPath valida la anulación de una transferencia despachada,
// la reversión inmediata de stock en origen y la prohibición de transiciones inválidas.
func TestTransfer_Cancel_HappyPath(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Crear saldo en Paita (30 unidades)
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Central",
		ReferenceText: "Guía-Cancel-Init",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 30},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ing-cancel-init")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	// Despacho de 10 piezas (Paita pasa a tener 20)
	dispBody := handlers.DispatchTransferRequest{
		OriginWarehouseID:      f.PaitaID,
		DestinationWarehouseID: f.TalaraID,
		Lines: []handlers.DispatchTransferLineRequest{
			{VariantID: f.VariantID, Quantity: 10},
		},
	}
	dispBytes, _ := json.Marshal(dispBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/transfers", bytes.NewReader(dispBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-dispatch-to-cancel")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	var dispRes usecases.DispatchTransferResult
	_ = json.Unmarshal(w.Body.Bytes(), &dispRes)
	transferID := dispRes.TransferID

	var stockPaita int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, f.VariantID).Scan(&stockPaita)
	if stockPaita != 20 {
		t.Fatalf("saldo Paita tras despacho: esperaba 20, obtuvo %d", stockPaita)
	}

	// Anulación por Encargado de almacén de origen
	cancelBody := handlers.CancelTransferRequest{Observations: "Cancelado por error de carga"}
	canBytes, _ := json.Marshal(cancelBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/cancel", transferID), bytes.NewReader(canBytes))
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-cancel-trans-01")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("anulación de transferencia: esperaba 200, obtuvo %d (%s)", w.Code, w.Body.String())
	}

	// Replay de anulación con misma Idempotency-Key -> 200 OK
	reqReplay := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/cancel", transferID), bytes.NewReader(canBytes))
	reqReplay.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", "idemp-cancel-trans-01")
	wReplay := httptest.NewRecorder()
	env.Router.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != http.StatusOK {
		t.Fatalf("replay anulación: esperaba 200, obtuvo %d (%s)", wReplay.Code, wReplay.Body.String())
	}

	// Saldo en Paita debe estar totalmente restaurado a 30
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, f.VariantID).Scan(&stockPaita)
	if stockPaita != 30 {
		t.Fatalf("saldo Paita tras anulación: esperaba 30 restaurado, obtuvo %d", stockPaita)
	}

	// Intentar recibir la transferencia anulada -> 409 Conflict (invalid_transition)
	recBody := handlers.ReceiveTransferRequest{
		Lines: []handlers.ReceiveTransferLineRequest{{VariantID: &f.VariantID, QuantityReceived: 10}},
	}
	rbBytes, _ := json.Marshal(recBody)
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/receive", transferID), bytes.NewReader(rbBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-rec-cancelled")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("recibir transferencia anulada: esperaba 409, obtuvo %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "invalid_transition") {
		t.Fatalf("esperaba error invalid_transition, obtuvo: %s", w.Body.String())
	}
}

// TestTransfer_ConcurrentReceiveAndCancel_DeterministicRace simula la concurrencia feroz donde
// recepción y anulación compiten por el bloqueo de la transferencia.
// Exactamente una debe triunfar (200 OK) y la otra debe fallar con 409 Conflict.
func TestTransfer_ConcurrentReceiveAndCancel_DeterministicRace(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Crear saldo inicial en Paita (50 unidades)
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Central",
		ReferenceText: "Guía-Race-Init",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 50},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-race-init")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	// Despachar 15 piezas
	dispBody := handlers.DispatchTransferRequest{
		OriginWarehouseID:      f.PaitaID,
		DestinationWarehouseID: f.TalaraID,
		Lines: []handlers.DispatchTransferLineRequest{
			{VariantID: f.VariantID, Quantity: 15},
		},
	}
	dispBytes, _ := json.Marshal(dispBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/transfers", bytes.NewReader(dispBytes))
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-dispatch-race")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	var dispRes usecases.DispatchTransferResult
	_ = json.Unmarshal(w.Body.Bytes(), &dispRes)
	transferID := dispRes.TransferID

	// Disparo simultáneo: Recepción vs Anulación
	var wg sync.WaitGroup
	wg.Add(2)

	var codeReceive, codeCancel int
	var bodyReceive, bodyCancel string

	go func() {
		defer wg.Done()
		recBody := handlers.ReceiveTransferRequest{
			Lines: []handlers.ReceiveTransferLineRequest{
				{VariantID: &f.VariantID, QuantityReceived: 15},
			},
		}
		rbBytes, _ := json.Marshal(recBody)
		reqRec := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/receive", transferID), bytes.NewReader(rbBytes))
		reqRec.Header.Set("Authorization", "Bearer "+f.AdminToken)
		reqRec.Header.Set("Content-Type", "application/json")
		reqRec.Header.Set("Idempotency-Key", "idemp-race-receive-action")
		wRec := httptest.NewRecorder()
		env.Router.ServeHTTP(wRec, reqRec)
		codeReceive = wRec.Code
		bodyReceive = wRec.Body.String()
	}()

	go func() {
		defer wg.Done()
		canBody := handlers.CancelTransferRequest{Observations: "Anulación en carrera"}
		cbBytes, _ := json.Marshal(canBody)
		reqCan := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/transfers/%s/cancel", transferID), bytes.NewReader(cbBytes))
		reqCan.Header.Set("Authorization", "Bearer "+f.AdminToken)
		reqCan.Header.Set("Content-Type", "application/json")
		reqCan.Header.Set("Idempotency-Key", "idemp-race-cancel-action")
		wCan := httptest.NewRecorder()
		env.Router.ServeHTTP(wCan, reqCan)
		codeCancel = wCan.Code
		bodyCancel = wCan.Body.String()
	}()

	wg.Wait()

	// Una debe haber tenido éxito (200) y la otra debe haber fallado (409)
	receiveWon := codeReceive == http.StatusOK && codeCancel == http.StatusConflict
	cancelWon := codeCancel == http.StatusOK && codeReceive == http.StatusConflict

	if !receiveWon && !cancelWon {
		t.Fatalf("resultado de carrera inesperado: receive=%d (%s), cancel=%d (%s)",
			codeReceive, bodyReceive, codeCancel, bodyCancel)
	}

	// Verificar consistencia estricta de saldos según el ganador
	var stockPaita, stockTalara int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.PaitaID, f.VariantID).Scan(&stockPaita)
	_ = env.Pool.QueryRow(env.Ctx, `SELECT COALESCE(current_stock, 0) FROM stock_balances WHERE warehouse_id = $1 AND variant_id = $2`, f.TalaraID, f.VariantID).Scan(&stockTalara)

	if receiveWon {
		if stockPaita != 35 || stockTalara != 15 {
			t.Fatalf("recepción ganó pero saldos incoherentes: paita=%d (esperaba 35), talara=%d (esperaba 15)", stockPaita, stockTalara)
		}
	} else {
		if stockPaita != 50 || stockTalara != 0 {
			t.Fatalf("anulación ganó pero saldos incoherentes: paita=%d (esperaba 50), talara=%d (esperaba 0)", stockPaita, stockTalara)
		}
	}
}

// TestTransfer_CrossTransfers_NoDeadlock valida que transferencias simultáneas y cruzadas
// (Paita -> Talara y Talara -> Paita) con las mismas variantes no caigan en deadlock gracias
// al ordenamiento canónico de bloqueo.
func TestTransfer_CrossTransfers_NoDeadlock(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// Crear stock en Paita y en Talara (40 cada una)
	for _, wID := range []uuid.UUID{f.PaitaID, f.TalaraID} {
		ingBody := handlers.RegisterIngressRequest{
			WarehouseID:   wID,
			ReasonCode:    "compra_aserradero",
			Supplier:      "Aserradero Central",
			ReferenceText: "Stock-Cruzado",
			Lines: []handlers.IngressLineItemRequest{
				{VariantID: f.VariantID, Quantity: 40},
			},
		}
		ingBytes, _ := json.Marshal(ingBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
		req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "idemp-cross-stock-"+wID.String()[:8])
		w := httptest.NewRecorder()
		env.Router.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("fallo al crear saldo en sede %s: %d", wID, w.Code)
		}
	}

	// 10 despachos concurrentes cruzados: 5 de Paita->Talara y 5 de Talara->Paita
	concurrency := 10
	var wg sync.WaitGroup
	wg.Add(concurrency)
	errorsChan := make(chan error, concurrency)

	for i := 0; i < concurrency; i++ {
		idx := i
		go func() {
			defer wg.Done()
			orig := f.PaitaID
			dest := f.TalaraID
			if idx%2 == 1 {
				orig = f.TalaraID
				dest = f.PaitaID
			}

			dispBody := handlers.DispatchTransferRequest{
				OriginWarehouseID:      orig,
				DestinationWarehouseID: dest,
				Lines: []handlers.DispatchTransferLineRequest{
					{VariantID: f.VariantID, Quantity: 2},
				},
			}
			dispBytes, _ := json.Marshal(dispBody)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/transfers", bytes.NewReader(dispBytes))
			req.Header.Set("Authorization", "Bearer "+f.AdminToken)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", fmt.Sprintf("idemp-cross-trans-%d", idx))
			w := httptest.NewRecorder()
			env.Router.ServeHTTP(w, req)

			if w.Code != http.StatusCreated {
				errorsChan <- fmt.Errorf("fallo despacho cruzado %d: code=%d body=%s", idx, w.Code, w.Body.String())
			}
		}()
	}

	wg.Wait()
	close(errorsChan)

	for err := range errorsChan {
		t.Fatalf("error en transferencias cruzadas: %v", err)
	}
}

// TestTransfer_CostVisibilityByRole verifica el estricto ocultamiento de costos unitarios
// para roles sin permiso ver_costos_compra (Ventas y Encargado de almacén).
func TestTransfer_CostVisibilityByRole(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAPIUserFixtures(t, env)

	// 1. Ingreso con costo realizado por Dueño (costo S/ 45.00)
	costStr := "45.00"
	ingBody := handlers.RegisterIngressRequest{
		WarehouseID:   f.PaitaID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Aserradero Costos",
		ReferenceText: "Guía-Costos-01",
		Lines: []handlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 30, UnitCost: &costStr},
		},
	}
	ingBytes, _ := json.Marshal(ingBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ing-cost-visible")
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("fallo al crear ingreso con costo: %d", w.Code)
	}

	// 2. Despacho de transferencia
	dispBody := handlers.DispatchTransferRequest{
		OriginWarehouseID:      f.PaitaID,
		DestinationWarehouseID: f.TalaraID,
		Lines: []handlers.DispatchTransferLineRequest{
			{VariantID: f.VariantID, Quantity: 10},
		},
	}
	dispBytes, _ := json.Marshal(dispBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/transfers", bytes.NewReader(dispBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-disp-cost-check")
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	var dispRes usecases.DispatchTransferResult
	_ = json.Unmarshal(w.Body.Bytes(), &dispRes)
	transferID := dispRes.TransferID

	// 3. Dueño consulta detalle: unit_cost DEBE estar presente
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/transfers/%s", transferID), nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("consulta dueño: code=%d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"unit_cost":"45.0000"`) {
		t.Fatalf("dueño debe ver unit_cost 45.0000, pero obtuvo: %s", w.Body.String())
	}

	// 4. Administrativo consulta detalle: unit_cost DEBE estar presente
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/transfers/%s", transferID), nil)
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("consulta administrativo: code=%d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"unit_cost":"45.0000"`) {
		t.Fatalf("administrativo debe ver unit_cost 45.0000, pero obtuvo: %s", w.Body.String())
	}

	// 5. Encargado de almacén consulta detalle: unit_cost DEBE estar OCULTO (cero fuga)
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/transfers/%s", transferID), nil)
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("consulta encargado: code=%d", w.Code)
	}
	if strings.Contains(strings.ToLower(w.Body.String()), `"unit_cost"`) {
		t.Fatalf("encargado NO debe ver unit_cost, fuga detectada: %s", w.Body.String())
	}

	// 6. Ventas consulta detalle: unit_cost DEBE estar OCULTO (cero fuga)
	req = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/transfers/%s", transferID), nil)
	req.Header.Set("Authorization", "Bearer "+f.VentasToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("consulta ventas: code=%d", w.Code)
	}
	if strings.Contains(strings.ToLower(w.Body.String()), `"unit_cost"`) {
		t.Fatalf("ventas NO debe ver unit_cost, fuga detectada: %s", w.Body.String())
	}
}
