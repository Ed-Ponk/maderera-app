package inventory_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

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

// 5. Idempotencia: misma clave con diferente payload produce CodeIdempotencyHashMismatch (409)
func TestInventory_Idempotency_DifferentPayload_409(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	idempKey := "diff-payload-" + uuid.New().String()
	hash1 := hex.EncodeToString([]byte("payload-1-hash-32-bytes-long----"))
	hash2 := hex.EncodeToString([]byte("payload-2-hash-32-bytes-long----"))

	// 1. Petición inicial con Payload 1 -> éxito
	res1, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
		IdempotencyKey:    idempKey,
		Endpoint:          "/api/v1/inventory/movements/ingress",
		RequestHash:       hash1,
	})
	if err != nil {
		t.Fatalf("peticion inicial debio ser exitosa: %v", err)
	}
	if res1 == nil || res1.Replayed {
		t.Fatal("res1 debio ser una ejecucion fresca")
	}

	// 2. Misma clave, mismo usuario y endpoint, pero diferente payload/hash -> 409 Conflict
	_, err = ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 20}},
		IdempotencyKey:    idempKey,
		Endpoint:          "/api/v1/inventory/movements/ingress",
		RequestHash:       hash2,
	})
	if err == nil {
		t.Fatal("debio fallar con 409 por payload diferente con la misma clave")
	}

	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeIdempotencyHashMismatch {
		t.Fatalf("esperaba CodeIdempotencyHashMismatch (409), obtuvo: %v", err)
	}
}

// 6. Idempotencia aislada por usuario y rol: respuesta guardada no se filtra entre usuarios
func TestInventory_Idempotency_RoleFilteredSavedResponse(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	ownerID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Crear usuario Encargado
	encargadoID := uuid.New()
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO users (id, email, full_name, password_hash, role_id, is_active, must_change_password, token_version)
		VALUES ($1, 'encargado-idemp@madererasjt.pe', 'Encargado Test', 'hash', 'encargado_almacen', true, false, 1)
	`, encargadoID)
	if err != nil {
		t.Fatalf("error creando usuario encargado: %v", err)
	}

	// Sembrar stock inicial suficiente
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 50, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 50
	`, variantID, paitaID)

	idempKey := "shared-key-test-" + uuid.New().String()
	hash := hex.EncodeToString([]byte("hash-idempotencia-aislada-32b---"))

	// 1. Dueño ejecuta salida con la clave
	resOwner, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           ownerID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Dueño-001",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
		IdempotencyKey:    idempKey,
		Endpoint:          "/api/v1/inventory/movements/exit",
		RequestHash:       hash,
	})
	if err != nil {
		t.Fatalf("salida dueno fallo: %v", err)
	}

	// 2. Encargado ejecuta con la MISMA clave: debido al aislamiento por user_id, NO obtiene la respuesta del Dueño
	resEncargado, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           encargadoID,
		ActorRole:         "encargado",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Encargado-001",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 3}},
		IdempotencyKey:    idempKey,
		Endpoint:          "/api/v1/inventory/movements/exit",
		RequestHash:       hash,
	})
	if err != nil {
		t.Fatalf("salida encargado fallo: %v", err)
	}

	if resOwner.DocumentID == resEncargado.DocumentID {
		t.Fatalf("violacion de aislamiento de idempotencia: el encargado recibio el documento del dueno: %s", resOwner.DocumentID)
	}
	if resEncargado.Replayed {
		t.Fatal("el resultado del encargado debio ser fresco, no un replay de otro usuario")
	}

	// 3. Replay del propio encargado reproduce su propia respuesta sin filtrar datos ajenos
	resReplay, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           encargadoID,
		ActorRole:         "encargado",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Encargado-001",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 3}},
		IdempotencyKey:    idempKey,
		Endpoint:          "/api/v1/inventory/movements/exit",
		RequestHash:       hash,
	})
	if err != nil {
		t.Fatalf("replay fallo: %v", err)
	}
	if !resReplay.Replayed {
		t.Fatal("debio ser replayed")
	}
	if resReplay.DocumentID != resEncargado.DocumentID {
		t.Fatalf("documentID discrepa en replay del encargado: %s vs %s", resReplay.DocumentID, resEncargado.DocumentID)
	}
}

// 7. Contención determinista en FOR UPDATE con pg_blocking_pids (sin sleeps)
func TestInventory_Concurrency_DeterministicRowLock_PgBlockingPids(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Sembrar stock inicial
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 20, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 20
	`, variantID, paitaID)

	// Iniciar transacción de retención de lock en conexión independiente (Tx1)
	tx1, err := env.Pool.Begin(env.Ctx)
	if err != nil {
		t.Fatalf("error iniciando Tx1: %v", err)
	}
	defer tx1.Rollback(env.Ctx)

	var tx1PID int
	err = tx1.QueryRow(env.Ctx, "SELECT pg_backend_pid()").Scan(&tx1PID)
	if err != nil {
		t.Fatalf("error obteniendo PID de Tx1: %v", err)
	}

	// Tx1 adquiere lock exclusivo FOR UPDATE sobre el saldo de la variante en Paita
	_, err = tx1.Exec(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2 FOR UPDATE
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error bloqueando fila en Tx1: %v", err)
	}

	// Lanzar Tx2 (salida concurrente a través del caso de uso) en segundo plano
	tx2Done := make(chan error, 1)
	go func() {
		_, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
			ActorID:           userID,
			ActorRole:         "dueño",
			ActorWarehouseIDs: []uuid.UUID{paitaID},
			WarehouseID:       paitaID,
			ReasonCode:        "venta_mostrador",
			ReferenceText:     "Boleta-Contencion-Lock",
			Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
		})
		tx2Done <- err
	}()

	// Pollear pg_stat_activity para verificar que Tx2 está activamente bloqueada por Tx1 (pg_blocking_pids)
	blockedConfirmed := false
	for attempt := 0; attempt < 50; attempt++ {
		var count int
		_ = env.Pool.QueryRow(env.Ctx, `
			SELECT count(*) FROM pg_stat_activity
			WHERE $1 = ANY(pg_blocking_pids(pid))
		`, tx1PID).Scan(&count)
		if count > 0 {
			blockedConfirmed = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if !blockedConfirmed {
		t.Fatal("no se confirmo contencion en PostgreSQL: Tx2 no aparecio en pg_blocking_pids de Tx1")
	}

	// Liberar el lock de Tx1 para que Tx2 proceda
	_ = tx1.Rollback(env.Ctx)

	// Tx2 debe completarse exitosamente una vez liberado el lock
	select {
	case err := <-tx2Done:
		if err != nil {
			t.Fatalf("Tx2 fallo tras desbloquearse: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout esperando a que Tx2 finalice tras liberar el lock")
	}
}

// 8. Dos salidas de 5 sobre stock 15 (ambas pasan, saldo final 5)
func TestInventory_Concurrency_TwoExitsUnderStock_BothPass(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Stock inicial = 15
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 15, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 15
	`, variantID, paitaID)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	results := make([]*usecases.RegisterExitResult, 2)
	startGate := make(chan struct{})

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startGate // Barrera

			res, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
				ActorID:           userID,
				ActorRole:         "dueño",
				ActorWarehouseIDs: []uuid.UUID{paitaID},
				WarehouseID:       paitaID,
				ReasonCode:        "venta_mostrador",
				ReferenceText:     fmt.Sprintf("Boleta-AmbasPasan-%d", idx),
				Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
			})
			errs[idx] = err
			results[idx] = res
		}(i)
	}

	close(startGate)
	wg.Wait()

	for i := 0; i < 2; i++ {
		if errs[i] != nil {
			t.Fatalf("hilo %d fallo inesperadamente: %v", i, errs[i])
		}
		if results[i] == nil {
			t.Fatalf("hilo %d retorno resultado nulo", i)
		}
	}

	// Comprobar saldo final exactamente 5 (15 - 5 - 5 = 5)
	var finalStock int
	err := env.Pool.QueryRow(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID).Scan(&finalStock)
	if err != nil {
		t.Fatalf("error consultando saldo final: %v", err)
	}
	if finalStock != 5 {
		t.Fatalf("saldo final corrupto: esperado 5, obtenido %d", finalStock)
	}
}

// 9. Ventas no puede registrar ingresos (rechazo previo a transacción)
func TestInventory_Permissions_VentasCannotIngress(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	_, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "ventas", // Rol de ventas
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err == nil {
		t.Fatal("debio fallar: ventas no tiene permiso para registrar ingresos")
	}

	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodePermissionDenied {
		t.Fatalf("esperaba error CodePermissionDenied (403), obtuvo: %v", err)
	}

	// Confirmar que no se insertó ningún documento en la base de datos
	var count int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT count(*) FROM movement_documents WHERE warehouse_id = $1`, paitaID).Scan(&count)
	if count != 0 {
		t.Fatalf("se creo documento indebido: %d", count)
	}
}

// 10. Usuario sin sede asignada no lee stock (alcance por sede)
func TestInventory_Scope_UserWithoutWarehouseCannotReadStock(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	stockUC := usecases.NewGetWarehouseStockUseCase(repo)

	userID, variantID, paitaID, talaraID := createTestFixtures(t, env)

	// Sembrar stock en Paita
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 42, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 42
	`, variantID, paitaID)

	// Caso A: Usuario administrativo sin ninguna sede asignada
	_, err := stockUC.Execute(env.Ctx, usecases.GetWarehouseStockInput{
		ActorID:           userID,
		ActorRole:         "administrativo",
		ActorWarehouseIDs: []uuid.UUID{}, // Sin sedes
		WarehouseID:       paitaID,
	})
	if err == nil {
		t.Fatal("debio fallar: usuario sin sede asignada no puede leer stock de Paita")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeWarehouseOutOfScope {
		t.Fatalf("esperaba CodeWarehouseOutOfScope, obtuvo: %v", err)
	}

	// Caso B: Usuario administrativo asignado solo a Talara intentando leer Paita
	_, err = stockUC.Execute(env.Ctx, usecases.GetWarehouseStockInput{
		ActorID:           userID,
		ActorRole:         "administrativo",
		ActorWarehouseIDs: []uuid.UUID{talaraID},
		WarehouseID:       paitaID,
	})
	if err == nil {
		t.Fatal("debio fallar: usuario de Talara no puede leer stock de Paita")
	}
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeWarehouseOutOfScope {
		t.Fatalf("esperaba CodeWarehouseOutOfScope para usuario fuera de sede, obtuvo: %v", err)
	}

	// Caso C: Usuario asignado a Paita lee stock exitosamente
	balances, err := stockUC.Execute(env.Ctx, usecases.GetWarehouseStockInput{
		ActorID:           userID,
		ActorRole:         "administrativo",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
	})
	if err != nil {
		t.Fatalf("lectura de stock autorizada debio ser exitosa: %v", err)
	}
	if len(balances) == 0 {
		t.Fatal("esperaba encontrar al menos 1 saldo en Paita")
	}
}

// 11. Dos salidas sin stock consecutivas no fallan por duplicado en outbox_events ni alerts
func TestInventory_UnstockedExit_ConsecutiveExitsNoOutboxDuplicate(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Habilitar allow_negative_stock en Paita para este test
	_, err := env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = true WHERE id = $1`, paitaID)
	if err != nil {
		t.Fatalf("error habilitando negative stock en Paita: %v", err)
	}
	defer func() {
		_, _ = env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = false WHERE id = $1`, paitaID)
	}()

	// Saldo inicial = 0
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 0, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 0
	`, variantID, paitaID)

	// Salida 1: 5 unidades sin stock
	res1, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Unstocked-1",
		Observations:      "Salida autorizada sin stock fisico previo 1",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("salida sin stock 1 debio ser exitosa: %v", err)
	}
	if !res1.HasUnstockedExit {
		t.Fatal("res1 debio tener HasUnstockedExit = true")
	}

	// Salida 2 consecutiva: 8 unidades sin stock para la misma variante y sede
	res2, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Unstocked-2",
		Observations:      "Salida autorizada sin stock fisico previo 2",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 8}},
	})
	if err != nil {
		t.Fatalf("salida sin stock 2 consecutiva fallo por conflicto indebido: %v", err)
	}
	if !res2.HasUnstockedExit {
		t.Fatal("res2 debio tener HasUnstockedExit = true")
	}

	// Saldo final en la base de datos debe ser exactamente -13 (0 - 5 - 8)
	var finalStock int
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID).Scan(&finalStock)
	if err != nil {
		t.Fatalf("error consultando saldo final: %v", err)
	}
	if finalStock != -13 {
		t.Fatalf("saldo final corrupto: esperado -13, obtenido %d", finalStock)
	}

	// Verificar que en outbox_events existe exactamente 1 evento pendiente para este dedup_key (ON CONFLICT DO NOTHING)
	dedupKey := fmt.Sprintf("negative_stock:%s:%s", paitaID, variantID)
	var pendingCount int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM outbox_events WHERE dedup_key = $1 AND status = 'pending'
	`, dedupKey).Scan(&pendingCount)
	if pendingCount != 1 {
		t.Fatalf("outbox_events debio tener exactamente 1 evento pendiente deduplicado, encontrados: %d", pendingCount)
	}
}

// 12. El kardex ordena estrictamente por seq monótona ascendente
func TestInventory_Kardex_MonotonicSeqOrdering(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Sembrar saldo inicial = 0
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 0, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 0
	`, variantID, paitaID)

	// Secuencia de movimientos cronológicos:
	// 1. Ingreso de 20
	_, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 20}},
	})
	if err != nil {
		t.Fatalf("ingreso 1 fallo: %v", err)
	}

	// 2. Salida de 5
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Kardex-1",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("salida 1 fallo: %v", err)
	}

	// 3. Ingreso de 15
	_, err = ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 15}},
	})
	if err != nil {
		t.Fatalf("ingreso 2 fallo: %v", err)
	}

	// 4. Salida de 10
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Kardex-2",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("salida 2 fallo: %v", err)
	}

	// Consultar kardex ordenado por seq ASC
	rows, err := env.Pool.Query(env.Ctx, `
		SELECT seq, quantity_delta
		FROM movement_lines
		WHERE warehouse_id = $1 AND variant_id = $2
		ORDER BY seq ASC
	`, paitaID, variantID)
	if err != nil {
		t.Fatalf("error consultando kardex: %v", err)
	}
	defer rows.Close()

	type kardexRow struct {
		seq   int64
		delta int
	}
	var history []kardexRow
	for rows.Next() {
		var r kardexRow
		if err := rows.Scan(&r.seq, &r.delta); err != nil {
			t.Fatalf("error escaneando fila de kardex: %v", err)
		}
		history = append(history, r)
	}

	if len(history) != 4 {
		t.Fatalf("esperaba 4 lineas en kardex, encontradas: %d", len(history))
	}

	expectedDeltas := []int{20, -5, 15, -10}
	for i := 0; i < len(history); i++ {
		if history[i].delta != expectedDeltas[i] {
			t.Errorf("fila %d: delta esperado %d, obtenido %d", i, expectedDeltas[i], history[i].delta)
		}
		if i > 0 && history[i].seq <= history[i-1].seq {
			t.Fatalf("violacion de monotonia en seq: fila %d seq=%d no es mayor a fila previa seq=%d", i, history[i].seq, history[i-1].seq)
		}
	}
}

// 13. Encargado puede registrar salidas sin stock cuando allow_negative_stock es true y provee observación
func TestInventory_Exit_EncargadoCanRegisterUnstockedExitWithObservation(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	exitUC := usecases.NewRegisterExitUseCase(repo)

	_, variantID, paitaID, _ := createTestFixtures(t, env)

	// Crear usuario Encargado asignado a Paita
	encargadoID := uuid.New()
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO users (id, email, full_name, password_hash, role_id, is_active, must_change_password, token_version)
		VALUES ($1, 'encargado-salida@madererasjt.pe', 'Encargado Salida', 'hash', 'encargado_almacen', true, false, 1)
	`, encargadoID)

	// Habilitar allow_negative_stock en Paita
	_, _ = env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = true WHERE id = $1`, paitaID)
	defer func() {
		_, _ = env.Pool.Exec(env.Ctx, `UPDATE warehouses SET allow_negative_stock = false WHERE id = $1`, paitaID)
	}()

	// Saldo inicial = 2
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 2, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 2
	`, variantID, paitaID)

	// 1. Encargado intenta salida sin stock SIN observación -> falla por validación de entrada
	_, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           encargadoID,
		ActorRole:         "encargado",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Encargado-SinObs",
		Observations:      "", // Vacía
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
	})
	if err == nil {
		t.Fatal("debio fallar: salida sin stock exige observacion obligatoria")
	}

	// 2. Encargado intenta salida sin stock CON observación -> ÉXITO (saldo baja a -3)
	res, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           encargadoID,
		ActorRole:         "encargado",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Encargado-ConObs",
		Observations:      "Autorizado despacho por atencion urgente en obra",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("el encargado debio poder registrar la salida sin stock con observacion: %v", err)
	}
	if !res.HasUnstockedExit {
		t.Fatal("debio marcar HasUnstockedExit = true")
	}

	var currentStock int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID).Scan(&currentStock)
	if currentStock != -3 {
		t.Fatalf("saldo debio ser -3, obtenido %d", currentStock)
	}
}

// 14. Alerta de stock mínimo: cruce descendente y rearmado al superar el umbral
func TestInventory_Alerts_MinStockDownwardCrossingAndRearming(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	exitUC := usecases.NewRegisterExitUseCase(repo)
	ingressUC := usecases.NewRegisterIngressUseCase(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Configurar stock mínimo = 10 para esta variante y sede
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO variant_min_stocks (variant_id, warehouse_id, quantity, updated_at)
		VALUES ($1, $2, 10, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET quantity = 10
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error configurando stock minimo: %v", err)
	}

	// Stock inicial = 15 (> 10)
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 15, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 15
	`, variantID, paitaID)

	minDedupKey := fmt.Sprintf("min_stock:%s:%s", paitaID, variantID)

	// Salida 1: 3 unidades -> nuevo saldo = 12 (12 >= 10: NO cruza umbral descendente)
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Min-1",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 3}},
	})
	if err != nil {
		t.Fatalf("salida 1 fallo: %v", err)
	}

	var alertCount int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL
	`, minDedupKey).Scan(&alertCount)
	if alertCount != 0 {
		t.Fatalf("no debio generarse alerta de stock minimo con saldo 12 >= 10, encontradas: %d", alertCount)
	}

	// Salida 2: 5 unidades -> nuevo saldo = 7 (7 < 10: ¡CRUCE DESCENDENTE!)
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Min-2",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("salida 2 fallo: %v", err)
	}

	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL
	`, minDedupKey).Scan(&alertCount)
	if alertCount != 1 {
		t.Fatalf("debio generarse exactamente 1 alerta activa de stock minimo por cruce descendente, encontradas: %d", alertCount)
	}

	// Salida 3: 2 unidades -> nuevo saldo = 5 (5 < 10, pero ya estaba en déficit: NO cruce descendente)
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Min-3",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("salida 3 fallo: %v", err)
	}

	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL
	`, minDedupKey).Scan(&alertCount)
	if alertCount != 1 {
		t.Fatalf("salida subsecuente dentro del déficit no debio duplicar la alerta activa, encontradas: %d", alertCount)
	}

	// Ingreso de reposición: 10 unidades -> saldo sube de 5 a 15 (>= 10: Cruce ascendente -> Resuelve y rearma alerta)
	_, err = ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("ingreso de reposicion fallo: %v", err)
	}

	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL
	`, minDedupKey).Scan(&alertCount)
	if alertCount != 0 {
		t.Fatalf("la alerta debio haberse resuelto al superar el umbral minimo, activas encontradas: %d", alertCount)
	}

	// Salida 4: 8 unidades -> saldo cae de 15 a 7 (Nuevo cruce descendente -> Alerta rearmada se dispara)
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Min-4",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 8}},
	})
	if err != nil {
		t.Fatalf("salida 4 fallo: %v", err)
	}

	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL
	`, minDedupKey).Scan(&alertCount)
	if alertCount != 1 {
		t.Fatalf("la alerta rearmada debio registrarse activamente ante el nuevo cruce descendente, encontradas: %d", alertCount)
	}
}
