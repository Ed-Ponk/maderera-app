package catalog_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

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

func TestCatalog_PriceHistory_BtreeGist_RejectsOverlappingRanges(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Obtener sede Paita y producto base
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes: %v", err)
	}
	paitaID := warehouses[0].ID

	products, err := env.Catalog.Repo.ListProducts(env.Ctx, "tablon")
	if err != nil || len(products) == 0 {
		t.Fatalf("no se encontró producto base: %v", err)
	}

	// 2. Insertar variante de prueba directamente
	variantID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, sku, attributes, canonical_key)
		VALUES ($1, $2, 'tablon', 'TEST-GIST-VAR', '{"especie":"tornillo"}'::jsonb, '{"especie":"tornillo"}')
	`, variantID, products[0].ID)
	if err != nil {
		t.Fatalf("error insertando variante: %v", err)
	}

	// 3. Insertar primer rango de vigencia: [T0, T2)
	baseTime := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	t0 := baseTime
	t2 := baseTime.Add(2 * time.Hour)
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variant_prices (variant_id, warehouse_id, price_pen, valid_from, valid_to)
		VALUES ($1, $2, 10.0000, $3, $4)
	`, variantID, paitaID, t0, t2)
	if err != nil {
		t.Fatalf("fallo insertando primer rango de precio: %v", err)
	}

	// 4. Intentar insertar segundo rango superpuesto: [T1, T3) donde T0 < T1 < T2
	t1 := baseTime.Add(1 * time.Hour)
	t3 := baseTime.Add(3 * time.Hour)
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variant_prices (variant_id, warehouse_id, price_pen, valid_from, valid_to)
		VALUES ($1, $2, 12.0000, $3, $4)
	`, variantID, paitaID, t1, t3)

	if err == nil {
		t.Fatalf("FALLO DE INTEGRIDAD: constraint btree_gist debió rechazar rangos temporales superpuestos")
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" {
		t.Errorf("código de error PostgreSQL esperado 23P01 (exclusion_violation), obtenido: %v", err)
	}
}

func TestCatalog_PriceHistory_PartialIndex_RejectsMultipleActivePrices(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes: %v", err)
	}
	paitaID := warehouses[0].ID

	products, err := env.Catalog.Repo.ListProducts(env.Ctx, "tablon")
	if err != nil || len(products) == 0 {
		t.Fatalf("no se encontró producto base: %v", err)
	}

	variantID := uuid.New()
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, sku, attributes, canonical_key)
		VALUES ($1, $2, 'tablon', 'TEST-PARTIAL-VAR', '{"especie":"cedro"}'::jsonb, '{"especie":"cedro"}')
	`, variantID, products[0].ID)
	if err != nil {
		t.Fatalf("error insertando variante: %v", err)
	}

	// 1. Insertar primer precio vigente con valid_to = NULL
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variant_prices (variant_id, warehouse_id, price_pen, valid_from, valid_to)
		VALUES ($1, $2, 15.0000, $3, NULL)
	`, variantID, paitaID, t0)
	if err != nil {
		t.Fatalf("fallo insertando primer precio vigente: %v", err)
	}

	// 2. Intentar insertar segundo precio vigente con valid_to = NULL para la misma variante y sede
	t1 := time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variant_prices (variant_id, warehouse_id, price_pen, valid_from, valid_to)
		VALUES ($1, $2, 16.0000, $3, NULL)
	`, variantID, paitaID, t1)

	if err == nil {
		t.Fatalf("FALLO DE INTEGRIDAD: índice parcial idx_variant_prices_current debió rechazar múltiples precios activos (valid_to IS NULL)")
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || (pgErr.Code != "23505" && pgErr.Code != "23P01") {
		t.Errorf("código de error PostgreSQL esperado 23505 (unique_violation) o 23P01 (exclusion_violation), obtenido: %v", err)
	}
}

func TestCatalog_PriceHistory_ConcurrentUpdate_OneSucceedsOtherGets409(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	// 1. Sede Paita
	warehouses, err := env.Identity.WarehouseRepo.ListActive(env.Ctx)
	if err != nil || len(warehouses) == 0 {
		t.Fatalf("error obteniendo sedes: %v", err)
	}
	paitaID := warehouses[0].ID

	// 2. Usuario Dueño
	ownerPass := "OwnerPriceConc2026!"
	hash, _ := auth.HashPassword(ownerPass)
	owner := &domain.User{
		ID:                 uuid.New(),
		Email:              "owner.concurrent@madererasjt.pe",
		FullName:           "Dueño Concurrencia Precios",
		PasswordHash:       hash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, owner)
	ownerToken, _ := auth.GenerateAccessToken(owner.ID, owner.Email, owner.RoleID, owner.TokenVersion, env.Config.JWTSecret, 1*time.Hour)

	// 3. Crear variante
	products, err := env.Catalog.Repo.ListProducts(env.Ctx, "tablon")
	if err != nil || len(products) == 0 {
		t.Fatalf("no se encontró producto base: %v", err)
	}

	varPayload := map[string]any{
		"product_id": products[0].ID,
		"sku":        "TABLON-CONC-2X8X12",
		"attributes": map[string]any{
			"especie": "tornillo",
			"calidad": "comercial",
			"espesor": "2",
			"ancho":   "8",
			"largo":   "12",
		},
	}
	vBody, _ := json.Marshal(varPayload)
	reqVar := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/products/%s/variants", products[0].ID), bytes.NewReader(vBody))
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

	// 4. Fijar precio inicial (Precio P0)
	initialPricePayload := map[string]string{
		"warehouse_id": paitaID.String(),
		"price":        "10.0000",
	}
	initBody, _ := json.Marshal(initialPricePayload)
	reqInit := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(initBody))
	reqInit.Header.Set("Authorization", "Bearer "+ownerToken)
	reqInit.Header.Set("Content-Type", "application/json")
	recInit := httptest.NewRecorder()
	env.Router.ServeHTTP(recInit, reqInit)
	if recInit.Code != http.StatusOK {
		t.Fatalf("fallo fijando precio inicial: %d", recInit.Code)
	}

	// 5. Iniciar Transacción A directamente en BD y adquirir bloqueo FOR UPDATE sobre la fila activa
	txA, err := env.Pool.Begin(env.Ctx)
	if err != nil {
		t.Fatalf("fallo iniciando txA: %v", err)
	}
	defer txA.Rollback(env.Ctx)

	var p0ID uuid.UUID
	err = txA.QueryRow(env.Ctx, `
		SELECT id FROM variant_prices
		WHERE variant_id = $1 AND warehouse_id = $2 AND valid_to IS NULL
		FOR UPDATE
	`, variantID, paitaID).Scan(&p0ID)
	if err != nil {
		t.Fatalf("txA no pudo bloquear precio vigente: %v", err)
	}

	// 6. Lanzar goroutine concurrente con la petición HTTP de cambio de precio (Transacción B)
	// Esta petición intentará hacer SELECT ... FOR UPDATE sobre la misma fila y se quedará bloqueada en PostgreSQL
	var wg sync.WaitGroup
	var httpStatus int
	var httpBody string

	wg.Add(1)
	go func() {
		defer wg.Done()
		payload := map[string]string{
			"warehouse_id": paitaID.String(),
			"price":        "12.0000",
		}
		pBody, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/catalog/variants/%s/prices", variantID), bytes.NewReader(pBody))
		req.Header.Set("Authorization", "Bearer "+ownerToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		env.Router.ServeHTTP(rec, req)
		httpStatus = rec.Code
		httpBody = rec.Body.String()
	}()

	// Pequeña espera para garantizar que la Transacción B ya entró a PostgreSQL y está bloqueada por txA
	time.Sleep(50 * time.Millisecond)

	// 7. En txA: cerrar la fila P0 e insertar nuevo precio P1 con valid_to = NULL, luego COMMIT
	_, err = txA.Exec(env.Ctx, `
		UPDATE variant_prices
		SET valid_to = transaction_timestamp()
		WHERE id = $1
	`, p0ID)
	if err != nil {
		t.Fatalf("error actualizando valid_to en txA: %v", err)
	}

	_, err = txA.Exec(env.Ctx, `
		INSERT INTO variant_prices (variant_id, warehouse_id, price_pen, valid_from, valid_to)
		VALUES ($1, $2, 11.5000, transaction_timestamp(), NULL)
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error insertando nuevo precio en txA: %v", err)
	}

	if err := txA.Commit(env.Ctx); err != nil {
		t.Fatalf("error en commit de txA: %v", err)
	}

	// 8. Esperar que la petición HTTP concurrente finalice tras el desbloqueo
	wg.Wait()

	// La transacción concurrente B debe ser rechazada con 409 Conflict al detectar el precio activo insertado por txA
	if httpStatus != http.StatusConflict {
		t.Fatalf("CONCURRENCIA: La transacción simultánea debió fallar con 409 Conflict, obtuvo: %d (body: %s)", httpStatus, httpBody)
	}
}
