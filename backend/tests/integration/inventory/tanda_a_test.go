package inventory_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/repositories"
	"maderera/backend/internal/inventory/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/tests/integration/testhelper"
)

// Helper para crear variantes de prueba en la base de datos
func createTestVariant(t *testing.T, env *testhelper.TestEnv) uuid.UUID {
	t.Helper()
	var productID uuid.UUID
	err := env.Pool.QueryRow(env.Ctx, `SELECT id FROM products LIMIT 1`).Scan(&productID)
	if err != nil {
		t.Fatalf("error obteniendo producto para variante de prueba: %v", err)
	}

	var productTypeID string
	err = env.Pool.QueryRow(env.Ctx, `SELECT product_type_id FROM products WHERE id = $1`, productID).Scan(&productTypeID)
	if err != nil {
		t.Fatalf("error obteniendo product_type_id: %v", err)
	}

	variantID := uuid.New()
	canonicalKey := fmt.Sprintf("test-key-%s", variantID.String())
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO variants (id, product_id, product_type_id, sku, canonical_key, attributes, is_active)
		VALUES ($1, $2, $3, $4, $5, '{}'::jsonb, true)
	`, variantID, productID, productTypeID, "SKU-"+variantID.String()[:8], canonicalKey)
	if err != nil {
		t.Fatalf("error creando variante de prueba: %v", err)
	}

	return variantID
}

// 1. Permiso por sede validado en el caso de uso ANTES de abrir la transacción (Talara vs Paita)
func TestInventory_ScopeValidationBeforeTransaction_TalaraVsPaita(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	adminUserID, variantID, paitaID, talaraID := createTestFixtures(t, env)

	// Usuario administrativo asignado SOLO a Paita
	adminWarehouseIDs := []uuid.UUID{paitaID}

	// 1. Intento de Ingreso en Talara (fuera de alcance)
	_, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           adminUserID,
		ActorRole:         "administrativo",
		ActorWarehouseIDs: adminWarehouseIDs,
		WarehouseID:       talaraID, // Talara no está en su alcance
		ReasonCode:        "compra_aserradero",
		Lines: []usecases.LineItemInput{
			{VariantID: variantID, Quantity: 10},
		},
	})
	if err == nil {
		t.Fatal("debio fallar por alcance de sede en ingreso para Talara")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeWarehouseOutOfScope {
		t.Errorf("esperaba error CodeWarehouseOutOfScope, obtuvo: %v", err)
	}

	// 2. Intento de Salida en Talara (fuera de alcance)
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           adminUserID,
		ActorRole:         "administrativo",
		ActorWarehouseIDs: adminWarehouseIDs,
		WarehouseID:       talaraID, // Talara no está en su alcance
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta B001-1",
		Lines: []usecases.LineItemInput{
			{VariantID: variantID, Quantity: 5},
		},
	})
	if err == nil {
		t.Fatal("debio fallar por alcance de sede en salida para Talara")
	}
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeWarehouseOutOfScope {
		t.Errorf("esperaba error CodeWarehouseOutOfScope en salida, obtuvo: %v", err)
	}

	// 3. Confirmar que ninguna fila ni documento se creo en Talara
	var count int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT count(*) FROM movement_documents WHERE warehouse_id = $1`, talaraID).Scan(&count)
	if count != 0 {
		t.Errorf("no debio crearse ningun documento en Talara, encontrados: %d", count)
	}
}

// 2. Dos salidas simultáneas con barrera (sin sleep): exactamente un 200/201 y un 409
func TestInventory_Concurrency_TwoSimultaneousExits_BarrierNoSleep(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Sembrar saldo inicial en Paita = 15 (allow_negative_stock = false)
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 15, now())
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error sembrando saldo inicial: %v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]*usecases.RegisterExitResult, 2)

	startGate := make(chan struct{})

	// Lanzar dos peticiones concurrentes de salida de 10 unidades cada una (total 20 > 15)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate // Barrera de sincronización determinista

			res, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
				ActorID:           userID,
				ActorRole:         "dueño",
				ActorWarehouseIDs: []uuid.UUID{paitaID},
				WarehouseID:       paitaID,
				ReasonCode:        "venta_mostrador",
				ReferenceText:     fmt.Sprintf("Boleta-Concurrente-%d", idx),
				Lines: []usecases.LineItemInput{
					{VariantID: variantID, Quantity: 10},
				},
				Endpoint:  "/api/v1/inventory/movements/exit",
				IPAddress: "127.0.0.1",
				UserAgent: "test-barrier",
			})
			errs[idx] = err
			results[idx] = res
		}(i)
	}

	close(startGate) // Disparar ambas peticiones simultáneamente
	wg.Wait()

	successCount := 0
	failureCount := 0

	for i := 0; i < 2; i++ {
		if errs[i] == nil && results[i] != nil {
			successCount++
		} else if errs[i] != nil {
			failureCount++
			var appErr *apperrors.DomainError
			if errors.As(errs[i], &appErr) && appErr.Code != apperrors.CodeInsufficientStock {
				t.Errorf("error inesperado en hilo %d: %v", i, errs[i])
			}
		}
	}

	if successCount != 1 || failureCount != 1 {
		t.Fatalf("concurrencia de salidas debio tener exactamente 1 exito y 1 fallo por saldo insuficiente, obtenido: exitos=%d, fallos=%d (err0=%v, err1=%v)",
			successCount, failureCount, errs[0], errs[1])
	}

	// Comprobar que el saldo final en la base de datos es exactamente 5 (15 - 10)
	var finalStock int
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID).Scan(&finalStock)
	if err != nil {
		t.Fatalf("error consultando saldo final: %v", err)
	}
	if finalStock != 5 {
		t.Fatalf("saldo final corrupto o mal actualizado: esperado 5, obtenido %d", finalStock)
	}
}

// 3. Creación simultánea de fila nueva en stock_balances con barrera (sin sleep)
func TestInventory_Concurrency_SimultaneousNewRowCreation_BarrierNoSleep(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo)

	userID, _, paitaID, _ := createTestFixtures(t, env)

	// Crear nueva variante sin fila previa en stock_balances
	newVariantID := createTestVariant(t, env)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]*usecases.RegisterIngressResult, 2)

	startGate := make(chan struct{})

	// Petición A: ingreso de 10 unidades
	// Petición B: ingreso de 20 unidades
	quantities := []int{10, 20}

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate // Barrera

			res, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
				ActorID:           userID,
				ActorRole:         "dueño",
				ActorWarehouseIDs: []uuid.UUID{paitaID},
				WarehouseID:       paitaID,
				ReasonCode:        "compra_aserradero",
				Lines: []usecases.LineItemInput{
					{VariantID: newVariantID, Quantity: quantities[idx]},
				},
				Endpoint:  "/api/v1/inventory/movements/ingress",
				IPAddress: "127.0.0.1",
				UserAgent: "test-barrier-new-row",
			})
			errs[idx] = err
			results[idx] = res
		}(i)
	}

	close(startGate)
	wg.Wait()

	for i := 0; i < 2; i++ {
		if errs[i] != nil {
			t.Fatalf("hilo %d fallo al crear/insertar simultaneamente nueva fila: %v", i, errs[i])
		}
	}

	// Comprobar que no hubo violación de clave primaria ni duplicados y la suma final es 30
	var finalStock int
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, newVariantID, paitaID).Scan(&finalStock)
	if err != nil {
		t.Fatalf("error consultando saldo de nueva fila: %v", err)
	}
	if finalStock != 30 {
		t.Fatalf("la suma consolidada final debio ser 30 (10+20), obtenida: %d", finalStock)
	}

	// Exactamente 1 fila creada en stock_balances
	var rowCount int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, newVariantID, paitaID).Scan(&rowCount)
	if rowCount != 1 {
		t.Fatalf("esperaba exactamente 1 fila en stock_balances, obtenidas: %d", rowCount)
	}
}

// 4. Idempotencia: dos peticiones simultáneas con la misma clave mediante barrera (sin sleep)
func TestInventory_Concurrency_Idempotency_BarrierNoSleep(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	idempKey := "barrier-idemp-test-" + uuid.New().String()
	hashBytes := sha256.Sum256([]byte("payload-idempotente-prueba"))
	reqHash := hex.EncodeToString(hashBytes[:])

	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]*usecases.RegisterIngressResult, 2)

	startGate := make(chan struct{})

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate // Barrera

			res, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
				ActorID:           userID,
				ActorRole:         "dueño",
				ActorWarehouseIDs: []uuid.UUID{paitaID},
				WarehouseID:       paitaID,
				ReasonCode:        "compra_aserradero",
				Lines: []usecases.LineItemInput{
					{VariantID: variantID, Quantity: 25},
				},
				IdempotencyKey: idempKey,
				Endpoint:       "/api/v1/inventory/movements/ingress",
				RequestHash:    reqHash,
				IPAddress:      "127.0.0.1",
				UserAgent:      "test-idemp-barrier",
			})
			errs[idx] = err
			results[idx] = res
		}(i)
	}

	close(startGate)
	wg.Wait()

	for i := 0; i < 2; i++ {
		if errs[i] != nil {
			t.Fatalf("hilo %d fallo en idempotencia: %v", i, errs[i])
		}
	}

	// Exactamente un resultado nuevo y uno reproducido (replayed)
	replayedCount := 0
	freshCount := 0
	for i := 0; i < 2; i++ {
		if results[i].Replayed {
			replayedCount++
		} else {
			freshCount++
		}
	}

	if freshCount != 1 || replayedCount != 1 {
		t.Fatalf("esperaba exactamente 1 ejecucion fresca y 1 replayed, obtenido: fresca=%d, replayed=%d", freshCount, replayedCount)
	}

	// Ambos hilos deben devolver exactamente el mismo DocumentID
	if results[0].DocumentID != results[1].DocumentID {
		t.Fatalf("los DocumentID discrepan entre hilos: %s vs %s", results[0].DocumentID, results[1].DocumentID)
	}

	// Comprobar que en la base de datos se registró exactamente UN documento de movimiento
	var docCount int
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM movement_documents WHERE id = $1
	`, results[0].DocumentID).Scan(&docCount)
	if err != nil {
		t.Fatalf("error consultando documento: %v", err)
	}
	if docCount != 1 {
		t.Fatalf("se crearon documentos duplicados en la base de datos: %d", docCount)
	}
}
