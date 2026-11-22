package notifications_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	inventoryhandlers "maderera/backend/internal/inventory/handlers"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

type alertFixtures struct {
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

func setupAlertFixtures(t *testing.T, env *testhelper.TestEnv) alertFixtures {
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
	// Talara permite stock negativo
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

	ownerID, ownerTok := createToken(fmt.Sprintf("owner_%s@maderera.pe", uuid.New().String()[:6]), "dueño", []uuid.UUID{paitaID, talaraID})
	adminID, adminTok := createToken(fmt.Sprintf("admin_%s@maderera.pe", uuid.New().String()[:6]), "administrativo", []uuid.UUID{talaraID})
	ventasID, ventasTok := createToken(fmt.Sprintf("ventas_%s@maderera.pe", uuid.New().String()[:6]), "ventas", []uuid.UUID{talaraID})
	encargadoID, encargadoTok := createToken(fmt.Sprintf("enc_%s@maderera.pe", uuid.New().String()[:6]), "encargado_almacen", []uuid.UUID{talaraID})

	return alertFixtures{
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

func TestAlerts_NegativeStock_Lifecycle_And_AutoResolution(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAlertFixtures(t, env)

	// 1. Salida en descubierto en Talara (saldo pasa a -10) -> Se genera alerta stock_negativo y outbox
	exitBody := inventoryhandlers.RegisterExitRequest{
		WarehouseID:   f.TalaraID,
		ReasonCode:    "venta_mostrador",
		Observations:  "Cliente Emergencia - Salida autorizada sin stock",
		ReferenceText: "Doc-Salida-001",
		Lines: []inventoryhandlers.ExitLineItemRequest{
			{VariantID: f.VariantID, Quantity: 10},
		},
	}
	exitBytes, _ := json.Marshal(exitBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/exit", bytes.NewReader(exitBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-exit-unstocked-"+uuid.New().String())
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("salida sin stock: esperaba 201, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	// Verificar alerta en BD
	var alertID uuid.UUID
	var alertType string
	var resolvedAt *time.Time
	var resolvedBy *uuid.UUID
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT id, alert_type, resolved_at, resolved_by
		FROM alerts
		WHERE (payload->>'variant_id')::uuid = $1 AND (payload->>'warehouse_id')::uuid = $2
	`, f.VariantID, f.TalaraID).Scan(&alertID, &alertType, &resolvedAt, &resolvedBy)
	if err != nil {
		t.Fatalf("no se encontro alerta para variante con stock negativo: %v", err)
	}

	if alertType != "stock_negativo" {
		t.Errorf("alert_type esperado 'stock_negativo', obtuvo '%s'", alertType)
	}
	if resolvedAt != nil {
		t.Errorf("la alerta deberia estar pendiente (resolved_at=nil), tiene: %v", resolvedAt)
	}

	// Verificar evento en outbox
	var outboxEventID uuid.UUID
	var outboxStatus string
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT id, status
		FROM outbox_events
		WHERE event_type = 'inventory.negative_stock' AND (payload->>'variant_id')::uuid = $1
	`, f.VariantID).Scan(&outboxEventID, &outboxStatus)
	if err != nil {
		t.Fatalf("no se encontro evento outbox inventory.negative_stock: %v", err)
	}
	if outboxStatus != "pending" {
		t.Errorf("outbox status esperado 'pending', obtuvo '%s'", outboxStatus)
	}

	// 2. Regularización de stock negativo (Ingreso de 15 unidades -> Saldo final = +5 >= 0)
	// Precisión 3: Se debe resolver automáticamente en la misma transacción (resolved_at != nil, resolved_by = nil)
	// y encolar evento inventory.stock_regularized en outbox
	unitCost := "10.0000"
	ingressBody := inventoryhandlers.RegisterIngressRequest{
		WarehouseID:   f.TalaraID,
		ReasonCode:    "compra_aserradero",
		Supplier:      "Proveedor Regularizacion",
		ReferenceText: "Doc-Reg-001",
		Lines: []inventoryhandlers.IngressLineItemRequest{
			{VariantID: f.VariantID, Quantity: 15, UnitCost: &unitCost},
		},
	}
	ingressBytes, _ := json.Marshal(ingressBody)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/inventory/ingress", bytes.NewReader(ingressBytes))
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idemp-ingress-regularize-"+uuid.New().String())
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("ingreso de regularizacion: esperaba 201, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	// Verificar resolución automática en la alerta
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT resolved_at, resolved_by
		FROM alerts
		WHERE id = $1
	`, alertID).Scan(&resolvedAt, &resolvedBy)
	if err != nil {
		t.Fatalf("error consultando alerta resuelta: %v", err)
	}

	if resolvedAt == nil {
		t.Fatalf("FALLO DE PRECISIÓN 3: la alerta stock_negativo no se resolvió automáticamente tras regularizar saldo a >= 0")
	}
	if resolvedBy != nil {
		t.Errorf("resolución automática debe tener resolved_by=nil, obtuvo: %v", resolvedBy)
	}

	// Verificar evento de regularización en outbox
	var regEventID uuid.UUID
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT id
		FROM outbox_events
		WHERE event_type = 'inventory.stock_regularized' AND (payload->>'variant_id')::uuid = $1
	`, f.VariantID).Scan(&regEventID)
	if err != nil {
		t.Fatalf("no se encontro evento outbox inventory.stock_regularized: %v", err)
	}

	// 3. Procesamiento de Outbox Worker
	if env.Notifications != nil && env.Notifications.Worker != nil {
		processed, err := env.Notifications.Worker.TriggerOnce(env.Ctx)
		if err != nil {
			t.Fatalf("error ejecutando Worker.TriggerOnce: %v", err)
		}
		if processed == 0 {
			t.Errorf("se esperaba que el worker procese al menos 1 evento pendiente, procesó 0")
		}

		// Verificar que el evento pasó a published
		var finalStatus string
		_ = env.Pool.QueryRow(env.Ctx, `SELECT status FROM outbox_events WHERE id = $1`, outboxEventID).Scan(&finalStatus)
		if finalStatus != "published" {
			t.Errorf("outbox event status esperado 'published', obtuvo '%s'", finalStatus)
		}
	}
}

func TestAlerts_RBAC_And_ManualResolution(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}
	f := setupAlertFixtures(t, env)

	// Crear una alerta de prueba pendiente en Paita
	alertID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO alerts (id, alert_type, dedup_key, severity, payload, created_at, updated_at)
		VALUES ($1, 'conciliacion', $2, 'warning', $3, now(), now())
	`, alertID, "test-dedup-"+alertID.String()[:8], fmt.Sprintf(`{"warehouse_id":"%s"}`, f.PaitaID))
	if err != nil {
		t.Fatalf("error insertando alerta de prueba: %v", err)
	}

	// 1. RBAC: Ventas intenta listar alertas -> 403 Forbidden
	req := httptest.NewRequest(http.MethodGet, "/api/v1/notifications/alerts", nil)
	req.Header.Set("Authorization", "Bearer "+f.VentasToken)
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("ventas listando alertas: esperaba 403, obtuvo %d", w.Code)
	}

	// 2. RBAC: Encargado intenta resolver alerta -> 403 Forbidden
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/notifications/alerts/%s/resolve", alertID), nil)
	req.Header.Set("Authorization", "Bearer "+f.EncargadoToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("encargado resolviendo alerta: esperaba 403, obtuvo %d", w.Code)
	}

	// 3. Alcance de sede: Administrativo de Talara intenta resolver alerta de Paita -> 403 WarehouseOutOfScope
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/notifications/alerts/%s/resolve", alertID), nil)
	req.Header.Set("Authorization", "Bearer "+f.AdminToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("admin fuera de alcance de sede: esperaba 403, obtuvo %d", w.Code)
	}

	// 4. Dueño (omnisciente) resuelve alerta -> 200 OK
	req = httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/notifications/alerts/%s/resolve", alertID), nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("dueno resolviendo alerta: esperaba 200, obtuvo %d (body: %s)", w.Code, w.Body.String())
	}

	// Verificar en BD que fue resuelta con resolved_by = OwnerID
	var resolvedBy *uuid.UUID
	var resolvedAt *time.Time
	err = env.Pool.QueryRow(env.Ctx, `SELECT resolved_at, resolved_by FROM alerts WHERE id = $1`, alertID).Scan(&resolvedAt, &resolvedBy)
	if err != nil {
		t.Fatalf("error consultando alerta resuelta por dueno: %v", err)
	}
	if resolvedAt == nil {
		t.Errorf("resolved_at no debe ser nil")
	}
	if resolvedBy == nil || *resolvedBy != f.OwnerID {
		t.Errorf("resolved_by esperado %s, obtuvo %v", f.OwnerID, resolvedBy)
	}

	// 5. Verificar contador de no leídas
	req = httptest.NewRequest(http.MethodGet, "/api/v1/notifications/alerts/unread-count", nil)
	req.Header.Set("Authorization", "Bearer "+f.OwnerToken)
	w = httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("unread count: esperaba 200, obtuvo %d", w.Code)
	}
	var countRes map[string]int
	_ = json.Unmarshal(w.Body.Bytes(), &countRes)
	if count, ok := countRes["unread_count"]; !ok || count < 0 {
		t.Errorf("campo unread_count no encontrado o invalido: %v", countRes)
	}
}
