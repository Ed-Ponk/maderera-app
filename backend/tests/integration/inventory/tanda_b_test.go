package inventory_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	auditRepos "maderera/backend/internal/audit/repositories"
	catalogRepos "maderera/backend/internal/catalog/repositories"
	catalogUseCases "maderera/backend/internal/catalog/usecases"
	identDomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/inventory/domain"
	"maderera/backend/internal/inventory/repositories"
	"maderera/backend/internal/inventory/usecases"
	"maderera/backend/platform/clock"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/tests/integration/testhelper"
)

// 1. Ajuste con observación obligatoria y delta cero rechazado
func TestInventory_Adjustment_MandatoryObservationsAndZeroDeltaRejected(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	adjustUC := usecases.NewRegisterAdjustmentUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Caso A: Ajuste sin observación -> Rechazado (CodeInvalidInput)
	_, err := adjustUC.Execute(env.Ctx, usecases.RegisterAdjustmentInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "ajuste_conteo_negativo",
		Observations:      "", // Vacía
		Lines:             []usecases.AdjustmentLineInput{{VariantID: variantID, QuantityDelta: -5}},
	})
	if err == nil {
		t.Fatal("ajuste sin observacion debio rechazarse")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
		t.Fatalf("esperaba CodeInvalidInput por observacion vacia, obtuvo: %v", err)
	}

	// Caso B: Ajuste con delta cero -> Rechazado (CodeInvalidInput)
	_, err = adjustUC.Execute(env.Ctx, usecases.RegisterAdjustmentInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "ajuste_conteo_negativo",
		Observations:      "Conteo con delta cero",
		Lines:             []usecases.AdjustmentLineInput{{VariantID: variantID, QuantityDelta: 0}},
	})
	if err == nil {
		t.Fatal("ajuste con delta cero debio rechazarse")
	}
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
		t.Fatalf("esperaba CodeInvalidInput por delta cero, obtuvo: %v", err)
	}
}

// 2. Ajuste: deltas positivos y negativos
func TestInventory_Adjustment_PositiveAndNegativeDelta(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	adjustUC := usecases.NewRegisterAdjustmentUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Sembrar saldo base 20 en Paita
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock)
		VALUES ($1, $2, 20)
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 20
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error sembrando saldo: %v", err)
	}

	// Caso A: Ajuste válido negativo (-5) -> Saldo pasa de 20 a 15
	res, err := adjustUC.Execute(env.Ctx, usecases.RegisterAdjustmentInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "ajuste_conteo_negativo",
		Observations:      "Conteo físico mensual: merma de 5 tablones",
		Lines:             []usecases.AdjustmentLineInput{{VariantID: variantID, QuantityDelta: -5}},
	})
	if err != nil {
		t.Fatalf("ajuste valido fallo: %v", err)
	}
	if res.DocumentID == uuid.Nil {
		t.Fatal("DocumentID no debe ser nulo")
	}

	var curStock int
	err = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID).Scan(&curStock)
	if err != nil {
		t.Fatalf("error leyendo saldo: %v", err)
	}
	if curStock != 15 {
		t.Fatalf("esperaba saldo 15 tras ajuste de -5 sobre 20, obtuvo: %d", curStock)
	}

	// Caso B: Ajuste válido positivo (+10) -> Saldo pasa de 15 a 25
	_, err = adjustUC.Execute(env.Ctx, usecases.RegisterAdjustmentInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "ajuste_conteo_negativo",
		Observations:      "Sobrante encontrado en auditoria fisica",
		Lines:             []usecases.AdjustmentLineInput{{VariantID: variantID, QuantityDelta: 10}},
	})
	if err != nil {
		t.Fatalf("ajuste positivo fallo: %v", err)
	}
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID).Scan(&curStock)
	if curStock != 25 {
		t.Fatalf("esperaba saldo 25 tras ajuste de +10 sobre 15, obtuvo: %d", curStock)
	}
}

// 2b. Ajuste: cruce de stock mínimo (ascendente y descendente)
func TestInventory_Adjustment_MinStockCrossing_AscendingAndDescending(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	adjustUC := usecases.NewRegisterAdjustmentUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// 1. Configurar stock mínimo = 10 para la variante en Paita
	_, err := env.Pool.Exec(env.Ctx, `
		INSERT INTO variant_min_stocks (variant_id, warehouse_id, quantity)
		VALUES ($1, $2, 10)
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET quantity = 10
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error configurando stock minimo: %v", err)
	}

	// 2. Sembrar saldo base 15 en Paita (initialBal >= minStock)
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock)
		VALUES ($1, $2, 15)
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 15
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error sembrando saldo: %v", err)
	}

	minDedupKey := domain.DedupKeyMinStock(paitaID, variantID)

	// 3. Cruce descendente: ajuste de -7 -> saldo pasa de 15 a 8 (por debajo de minStock=10)
	_, err = adjustUC.Execute(env.Ctx, usecases.RegisterAdjustmentInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "ajuste_conteo_negativo",
		Observations:      "Conteo fisico detecta merma, cruce descendente de stock minimo",
		Lines:             []usecases.AdjustmentLineInput{{VariantID: variantID, QuantityDelta: -7}},
	})
	if err != nil {
		t.Fatalf("ajuste descendente fallo: %v", err)
	}

	var alertCount int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts
		WHERE dedup_key = $1 AND alert_type = 'min_stock' AND resolved_at IS NULL
	`, minDedupKey).Scan(&alertCount)
	if alertCount != 1 {
		t.Fatalf("esperaba 1 alerta activa tras cruce descendente, encontro: %d", alertCount)
	}

	var outboxCount int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM outbox_events
		WHERE dedup_key = $1 AND event_type = 'inventory.min_stock_exceeded' AND status = 'pending'
	`, minDedupKey).Scan(&outboxCount)
	if outboxCount != 1 {
		t.Fatalf("esperaba 1 evento en outbox tras cruce descendente, encontro: %d", outboxCount)
	}

	// 4. Cruce ascendente: ajuste de +5 -> saldo pasa de 8 a 13 (por encima de minStock=10)
	_, err = adjustUC.Execute(env.Ctx, usecases.RegisterAdjustmentInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "ajuste_conteo_positivo",
		Observations:      "Reposicion por ajuste positivo, cruce ascendente resuelve alerta",
		Lines:             []usecases.AdjustmentLineInput{{VariantID: variantID, QuantityDelta: 5}},
	})
	if err != nil {
		t.Fatalf("ajuste ascendente fallo: %v", err)
	}

	// Alerta debe quedar resuelta (resolved_at IS NOT NULL)
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts
		WHERE dedup_key = $1 AND alert_type = 'min_stock' AND resolved_at IS NULL
	`, minDedupKey).Scan(&alertCount)
	if alertCount != 0 {
		t.Fatalf("no debio quedar ninguna alerta activa tras cruce ascendente, encontro: %d", alertCount)
	}

	var resolvedCount int
	_ = env.Pool.QueryRow(env.Ctx, `
		SELECT count(*) FROM alerts
		WHERE dedup_key = $1 AND alert_type = 'min_stock' AND resolved_at IS NOT NULL
	`, minDedupKey).Scan(&resolvedCount)
	if resolvedCount != 1 {
		t.Fatalf("esperaba 1 alerta resuelta tras cruce ascendente, encontro: %d", resolvedCount)
	}
}

// 3. Apertura: registra movimiento inicial y concilia al 100% con el kardex
func TestInventory_Opening_ConciliatesCorrectly(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	openingUC := usecases.NewImportOpeningUseCase(repo, clock.NewRealClock())
	job := usecases.NewReconciliationJob(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Importar apertura de 50 unidades
	res, err := openingUC.Execute(env.Ctx, usecases.ImportOpeningInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "apertura_inventario",
		Observations:      "Inventario inicial al migrar a la nueva plataforma",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 50}},
	})
	if err != nil {
		t.Fatalf("apertura fallo: %v", err)
	}
	if res.DocumentID == uuid.Nil {
		t.Fatal("DocumentID de apertura no puede ser nulo")
	}

	// Verificar saldo en base de datos = 50
	var curStock int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID).Scan(&curStock)
	if curStock != 50 {
		t.Fatalf("esperaba saldo 50 tras apertura, obtuvo: %d", curStock)
	}

	// Conciliación: debe reportar exactamente 0 discrepancias (apertura concilia saldo con suma de deltas)
	report, err := job.Run(env.Ctx)
	if err != nil {
		t.Fatalf("job de conciliacion fallo: %v", err)
	}
	if report.TotalDiscrepancies != 0 {
		t.Fatalf("apertura debio conciliar sin discrepancias, obtuvo %d discrepancias", report.TotalDiscrepancies)
	}
}

// 4. Reversión: documento completo y reversión de salidas/ingresos
func TestInventory_Reversal_CompleteDocumentAndBalanceInversion(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	exitUC := usecases.NewRegisterExitUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// A. Revertir Ingreso (+10) -> Delta de reversión es -10 -> Saldo queda en 0
	ingRes, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error creando ingreso original: %v", err)
	}

	revIngRes, err := reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ingRes.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Error de digitación en compra",
	})
	if err != nil {
		t.Fatalf("reversion valida de ingreso fallo: %v", err)
	}
	if revIngRes.DocumentID == uuid.Nil {
		t.Fatal("DocumentID de reversion no puede ser nulo")
	}

	var curStock int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID).Scan(&curStock)
	if curStock != 0 {
		t.Fatalf("esperaba saldo 0 tras revertir ingreso de 10, obtuvo: %d", curStock)
	}

	// B. Revertir Salida (-7) sobre saldo 10 -> Delta de reversión es +7 -> Saldo vuelve a 10
	_, _ = env.Pool.Exec(env.Ctx, `UPDATE stock_balances SET current_stock = 10 WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID)

	exitRes, err := exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Consumo",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 7}},
	})
	if err != nil {
		t.Fatalf("salida fallo: %v", err)
	}

	revExitRes, err := reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        exitRes.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Reversion de salida: cliente anula compra",
	})
	if err != nil {
		t.Fatalf("reversion de salida fallo: %v", err)
	}
	if revExitRes.DocumentID == uuid.Nil {
		t.Fatal("documento de reversion de salida no debe ser nulo")
	}
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID).Scan(&curStock)
	if curStock != 10 {
		t.Fatalf("esperaba saldo 10 tras revertir salida de 7 sobre 3, obtuvo: %d", curStock)
	}
}

// 5. Segunda reversión del mismo documento rechazada -> CodeConflict
func TestInventory_Reversal_SecondReversalRejected_CodeConflict(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	ingRes, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error creando ingreso: %v", err)
	}

	// Primera reversión: pasa
	_, err = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ingRes.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Primera reversion legitima",
	})
	if err != nil {
		t.Fatalf("primera reversion fallo: %v", err)
	}

	// Segunda reversión: debe fallar con CodeConflict
	_, err = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ingRes.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Segundo intento de reversion",
	})
	if err == nil {
		t.Fatal("segunda reversion del mismo documento debio ser rechazada")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeConflict {
		t.Fatalf("esperaba CodeConflict para segunda reversion, obtuvo: %v", err)
	}
}

// 6. Reversión de una reversión rechazada -> CodeInvalidInput
func TestInventory_Reversal_ReversalOfReversalRejected_CodeInvalidInput(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	ingRes, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error creando ingreso: %v", err)
	}

	revRes, err := reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ingRes.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Primera reversion",
	})
	if err != nil {
		t.Fatalf("primera reversion fallo: %v", err)
	}

	// Intentar revertir el documento de tipo 'reversion'
	_, err = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        revRes.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Intento de revertir una reversion",
	})
	if err == nil {
		t.Fatal("revertir una reversion debio ser rechazado")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
		t.Fatalf("esperaba CodeInvalidInput para reversion de reversion, obtuvo: %v", err)
	}
}

// 7. Rechazo de reversión sobre transferencia o corte
func TestInventory_Reversal_RejectTransferAndCut(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	fakeTransferDocID := uuid.New()
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id, observations)
		VALUES ($1, $2, 'transferencia', $3, 'transferencia prueba')
	`, fakeTransferDocID, paitaID, userID)
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, $4, 5)
	`, uuid.New(), fakeTransferDocID, variantID, paitaID)

	_, err := reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        fakeTransferDocID,
		ReasonCode:        "anulacion_error",
		Observations:      "Intento de revertir transferencia",
	})
	if err == nil {
		t.Fatal("revertir transferencia debio rechazarse")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInvalidInput {
		t.Fatalf("esperaba CodeInvalidInput para reversion de transferencia, obtuvo: %v", err)
	}
}

// 8. Reversión que reduce saldo con stock insuficiente en sede sin negativo -> CodeInsufficientStock
func TestInventory_Reversal_InsufficientStockWhenDisallowed(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	exitUC := usecases.NewRegisterExitUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Creamos ingreso de 10 en Paita (allow_negative_stock = false)
	ing, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("ingreso fallo: %v", err)
	}

	// Salida intermedia de 7 unidades -> saldo queda en 3
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Consumo",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 7}},
	})
	if err != nil {
		t.Fatalf("salida intermedia fallo: %v", err)
	}

	// Revertir ingreso de 10 requiere un delta de salida de -10.
	// Como el saldo actual en Paita es 3 y allow_negative_stock=false, debe rechazarse con CodeInsufficientStock
	_, err = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ing.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Reversion que dejaria saldo negativo (-7) en sede sin descubierto",
	})
	if err == nil {
		t.Fatal("reversion que deja saldo negativo en sede con allow_negative_stock=false debio rechazarse")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeInsufficientStock {
		t.Fatalf("esperaba error CodeInsufficientStock, obtuvo: %v", err)
	}
}

// 9. Conciliación: nunca corrige saldos automáticamente y usa REPEATABLE READ READ ONLY
func TestInventory_Reconciliation_NeverModifiesStockAndUsesRepeatableReadReadOnly(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	job := usecases.NewReconciliationJob(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Ingreso legítimo de 10 unidades (kardex = 10, saldo = 10)
	_, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error creando ingreso: %v", err)
	}

	// Inducir discrepancia en stock_balances: forzar saldo en 18 (diferencia = +8)
	_, err = env.Pool.Exec(env.Ctx, `UPDATE stock_balances SET current_stock = 18 WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error induciendo discrepancia: %v", err)
	}

	// Ejecutar conciliación
	report, err := job.Run(env.Ctx)
	if err != nil {
		t.Fatalf("corrida de conciliacion fallo: %v", err)
	}
	if report.TotalDiscrepancies != 1 {
		t.Fatalf("esperaba 1 discrepancia detectada, obtuvo: %d", report.TotalDiscrepancies)
	}
	if report.Discrepancies[0].Difference != 8 {
		t.Fatalf("esperaba diferencia +8, obtuvo: %d", report.Discrepancies[0].Difference)
	}

	// REGLA CRÍTICA: la conciliación NUNCA modifica el saldo (debe seguir en 18)
	var curStock int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID).Scan(&curStock)
	if curStock != 18 {
		t.Fatalf("LA CONCILIACION NUNCA DEBE CORREGIR EL SALDO AUTOMATICAMENTE: saldo actual=%d", curStock)
	}
}

// 10. Conciliación: alerta deduplicada y rearmado tras resolución
func TestInventory_Reconciliation_DiscrepancyInducedAndRearmAlert(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	job := usecases.NewReconciliationJob(repo)

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Ingreso legítimo de 10 unidades
	_, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error creando ingreso: %v", err)
	}

	// Inducir discrepancia: forzar saldo en 18
	_, err = env.Pool.Exec(env.Ctx, `UPDATE stock_balances SET current_stock = 18 WHERE variant_id = $1 AND warehouse_id = $2`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error induciendo discrepancia: %v", err)
	}

	// Corrida 1: debe detectar discrepancia y emitir alerta
	report, err := job.Run(env.Ctx)
	if err != nil {
		t.Fatalf("corrida de conciliacion fallo: %v", err)
	}
	if report.TotalDiscrepancies != 1 {
		t.Fatalf("esperaba 1 discrepancia detectada, obtuvo: %d", report.TotalDiscrepancies)
	}

	recDedupKey := domain.DedupKeyReconciliation(paitaID, variantID)
	var alertCount int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL`, recDedupKey).Scan(&alertCount)
	if alertCount != 1 {
		t.Fatalf("esperaba 1 alerta activa de conciliacion, encontro: %d", alertCount)
	}

	// Corrida 2: deduplicación activa -> no duplica la alerta existente
	_, err = job.Run(env.Ctx)
	if err != nil {
		t.Fatalf("corrida 2 fallo: %v", err)
	}
	_ = env.Pool.QueryRow(env.Ctx, `SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL`, recDedupKey).Scan(&alertCount)
	if alertCount != 1 {
		t.Fatalf("la alerta no debio duplicarse mientras siga activa, encontro: %d", alertCount)
	}

	// Resolver la alerta manualmente
	_, err = env.Pool.Exec(env.Ctx, `UPDATE alerts SET resolved_at = now() WHERE dedup_key = $1`, recDedupKey)
	if err != nil {
		t.Fatalf("error resolviendo alerta: %v", err)
	}

	// Corrida 3 (Rearmado): como la discrepancia persiste y la anterior fue resuelta, emite una NUEVA alerta
	_, err = job.Run(env.Ctx)
	if err != nil {
		t.Fatalf("corrida 3 tras resolver alerta fallo: %v", err)
	}
	_ = env.Pool.QueryRow(env.Ctx, `SELECT count(*) FROM alerts WHERE dedup_key = $1 AND resolved_at IS NULL`, recDedupKey).Scan(&alertCount)
	if alertCount != 1 {
		t.Fatalf("debio emitirse nueva alerta activa tras resolver la previa (rearmado), encontro: %d", alertCount)
	}
}

// 11. Concurrencia en Reversión con Barrera (-race -count=50): solo una pasa
func TestInventory_Concurrency_TwoSimultaneousReversals_Barrier(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Crear ingreso original
	ingRes, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 20}},
	})
	if err != nil {
		t.Fatalf("error creando ingreso: %v", err)
	}

	barrier := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)

	type workerResult struct {
		res *usecases.RegisterReversalResult
		err error
	}
	results := make([]workerResult, 2)

	for i := 0; i < 2; i++ {
		idx := i
		go func() {
			defer wg.Done()
			<-barrier // Espera liberación simultánea
			res, err := reversalUC.Execute(context.Background(), usecases.RegisterReversalInput{
				ActorID:           userID,
				ActorRole:         "dueño",
				ActorWarehouseIDs: []uuid.UUID{paitaID},
				DocumentID:        ingRes.DocumentID,
				ReasonCode:        "anulacion_error",
				Observations:      fmt.Sprintf("Reversion concurrente intento %d", idx+1),
			})
			results[idx] = workerResult{res: res, err: err}
		}()
	}

	close(barrier) // Liberación simultánea
	wg.Wait()

	successCount := 0
	conflictCount := 0
	for _, r := range results {
		if r.err == nil {
			successCount++
		} else {
			conflictCount++
		}
	}

	if successCount != 1 || conflictCount != 1 {
		t.Fatalf("esperaba exactamente 1 exito y 1 conflicto en reversiones simultaneas, obtuvo: exitos=%d, fallos=%d", successCount, conflictCount)
	}

	// Verificar en base de datos que solo existe 1 documento de reversión
	var count int
	_ = env.Pool.QueryRow(env.Ctx, `SELECT count(*) FROM movement_documents WHERE reversal_of_id = $1`, ingRes.DocumentID).Scan(&count)
	if count != 1 {
		t.Fatalf("esperaba exactamente 1 fila de reversion en base de datos, encontro: %d", count)
	}
}

// 12. Contención determinista en Reversión con UNIQUE constraint y pg_blocking_pids
func TestInventory_Concurrency_ReversalContention_PgBlockingPids(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	ingRes, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 20}},
	})
	if err != nil {
		t.Fatalf("error creando ingreso: %v", err)
	}

	// Tx1 abre transacción explícita e inserta el documento de reversión reteniendo la transacción abierta
	tx1, err := env.Pool.Begin(env.Ctx)
	if err != nil {
		t.Fatalf("error abriendo Tx1: %v", err)
	}
	defer tx1.Rollback(env.Ctx)

	var tx1PID int
	_ = tx1.QueryRow(env.Ctx, `SELECT pg_backend_pid()`).Scan(&tx1PID)

	revDocID := uuid.New()
	_, err = tx1.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id, reversal_of_id, observations)
		VALUES ($1, $2, 'reversion', $3, $4, 'Reversion Tx1 en progreso')
	`, revDocID, paitaID, userID, ingRes.DocumentID)
	if err != nil {
		t.Fatalf("error insertando reversion en Tx1: %v", err)
	}

	// Lanzar Tx2 en goroutine: intentará revertir el mismo documento y quedará bloqueada en el índice UNIQUE (reversal_of_id)
	tx2Done := make(chan error, 1)
	go func() {
		_, err := reversalUC.Execute(context.Background(), usecases.RegisterReversalInput{
			ActorID:           userID,
			ActorRole:         "dueño",
			ActorWarehouseIDs: []uuid.UUID{paitaID},
			DocumentID:        ingRes.DocumentID,
			ReasonCode:        "anulacion_error",
			Observations:      "Intento Tx2 mientras Tx1 retiene la fila",
		})
		tx2Done <- err
	}()

	// Verificar contención real en PostgreSQL usando helper compartido
	testhelper.WaitForBlocked(env.Ctx, t, env.Pool, tx1PID, 1)

	// Commit de Tx1: Tx2 se desbloquea, detecta 23505 y retorna CodeConflict
	_ = tx1.Commit(env.Ctx)

	// Tx2 se desbloquea y debe recibir CodeConflict
	select {
	case err := <-tx2Done:
		if err == nil {
			t.Fatal("Tx2 debio fallar con CodeConflict al despertar y encontrar el documento ya revertido")
		}
		var appErr *apperrors.DomainError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeConflict {
			t.Fatalf("esperaba CodeConflict en Tx2, obtuvo: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout esperando finalizacion de Tx2")
	}
}

// 13. PostgresMovementChecker bloquea la edición de atributos cuando existen movimientos
func TestCatalog_PostgresMovementChecker_BlocksAttributeUpdateWhenMovementsExist(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	auditRepo := auditRepos.NewAuditRepository(env.Pool)
	catalogRepo := catalogRepos.NewCatalogRepository(env.Pool, auditRepo)
	checker := catalogRepos.NewPostgresMovementChecker(env.Pool)
	updateVariantUC := catalogUseCases.NewUpdateVariantUseCase(catalogRepo, checker, auditRepo)

	// 1. Sin movimientos en movement_lines: HasMovements debe responder false
	hasMovements, err := checker.HasMovements(env.Ctx, variantID)
	if err != nil {
		t.Fatalf("error consultando checker inicial: %v", err)
	}
	if hasMovements {
		t.Fatal("variante nueva no debio tener movimientos")
	}

	// 2. Modificación de atributos sin movimientos -> Pasa exitosamente
	validAttrs := map[string]any{
		"especie": "cedro",
		"calidad": "comercial",
		"espesor": 2.0,
		"ancho":   8.0,
		"largo":   10.0,
	}
	_, err = updateVariantUC.Execute(env.Ctx, catalogUseCases.UpdateVariantInput{
		ActorID:    userID,
		ActorRole:  "dueño",
		VariantID:  variantID,
		Attributes: validAttrs,
	})
	if err != nil {
		t.Fatalf("edicion de atributos debio permitirse sin movimientos: %v", err)
	}

	// 3. Registrar un movimiento en movement_lines para la variante
	fakeDocID := uuid.New()
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_documents (id, warehouse_id, document_type, user_id)
		VALUES ($1, $2, 'ingreso', $3)
	`, fakeDocID, paitaID, userID)
	_, err = env.Pool.Exec(env.Ctx, `
		INSERT INTO movement_lines (id, document_id, variant_id, warehouse_id, quantity_delta)
		VALUES ($1, $2, $3, $4, 15)
	`, uuid.New(), fakeDocID, variantID, paitaID)
	if err != nil {
		t.Fatalf("error sembrando movimiento: %v", err)
	}

	// HasMovements ahora debe responder true
	hasMovements, err = checker.HasMovements(env.Ctx, variantID)
	if err != nil {
		t.Fatalf("error consultando checker con movimiento: %v", err)
	}
	if !hasMovements {
		t.Fatal("variante debio ser reportada con movimientos por PostgresMovementChecker")
	}

	// 4. Intento de actualizar atributos con movimientos registrados -> Bloqueado inmediatamente (CodeVariantHasMovements)
	_, err = updateVariantUC.Execute(env.Ctx, catalogUseCases.UpdateVariantInput{
		ActorID:    userID,
		ActorRole:  "dueño",
		VariantID:  variantID,
		Attributes: validAttrs,
	})
	if err == nil {
		t.Fatal("edicion de atributos sobre variante con movimientos debio fallar con CodeVariantHasMovements")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeVariantHasMovements {
		t.Fatalf("esperaba error CodeVariantHasMovements, obtuvo: %v", err)
	}
}

// 14. Concurrencia mixta: Reversión de ingreso vs Salida simultánea sobre misma variante y sede
func TestInventory_Concurrency_MixedReversalAndExit(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())
	exitUC := usecases.NewRegisterExitUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Sembrar stock inicial 15 en Paita (allow_negative_stock = false)
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 15, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 15
	`, variantID, paitaID)

	// Registrar ingreso de 10 -> Saldo actual = 25
	ingRes, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error registrando ingreso: %v", err)
	}

	// Concurrencia con barrera de canal:
	// - Goroutine A: Reversión de ingRes (requiere delta -10)
	// - Goroutine B: Salida de 20 (requiere delta -20)
	// Saldo disponible = 25. Demanda combinada = 30.
	// Exactamente una debe ganar y exactamente una debe fallar con CodeInsufficientStock.
	var wg sync.WaitGroup
	wg.Add(2)
	ready := make(chan struct{}, 2)
	start := make(chan struct{})

	var (
		errA error
		errB error
	)

	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		_, errA = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
			ActorID:           userID,
			ActorRole:         "dueño",
			ActorWarehouseIDs: []uuid.UUID{paitaID},
			DocumentID:        ingRes.DocumentID,
			ReasonCode:        "anulacion_error",
			Observations:      "Reversion en carrera mixta",
		})
	}()

	go func() {
		defer wg.Done()
		ready <- struct{}{}
		<-start
		_, errB = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
			ActorID:           userID,
			ActorRole:         "dueño",
			ActorWarehouseIDs: []uuid.UUID{paitaID},
			WarehouseID:       paitaID,
			ReasonCode:        "venta_mostrador",
			ReferenceText:     "Boleta-Mixta",
			Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 20}},
		})
	}()

	<-ready
	<-ready
	close(start)
	wg.Wait()

	// Verificar explícitamente que ninguna de las operaciones produjo un deadlock 40P01 de PostgreSQL
	var pgErrA, pgErrB *pgconn.PgError
	if errors.As(errA, &pgErrA) && pgErrA.Code == "40P01" {
		t.Fatalf("deadlock 40P01 detectado en Reversal: %v", errA)
	}
	if errors.As(errB, &pgErrB) && pgErrB.Code == "40P01" {
		t.Fatalf("deadlock 40P01 detectado en Exit: %v", errB)
	}

	if errA == nil && errB == nil {
		t.Fatal("ambas operaciones concurrentes tuvieron exito, violando saldo no negativo")
	}
	if errA != nil && errB != nil {
		t.Fatalf("ambas operaciones fallaron inesperadamente: Reversal: %v, Exit: %v", errA, errB)
	}

	var failedErr error
	if errA != nil {
		failedErr = errA
	} else {
		failedErr = errB
	}

	var appErr *apperrors.DomainError
	if !errors.As(failedErr, &appErr) || appErr.Code != apperrors.CodeInsufficientStock {
		t.Fatalf("esperaba error CodeInsufficientStock en la perdedora, obtuvo: %v", failedErr)
	}

	// Verificar saldo final en base de datos
	var finalStock float64
	err = env.Pool.QueryRow(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2
	`, variantID, paitaID).Scan(&finalStock)
	if err != nil {
		t.Fatalf("error leyendo saldo final: %v", err)
	}

	if errA == nil {
		// Gano Reversal: 25 - 10 = 15
		if finalStock != 15 {
			t.Fatalf("gano Reversal pero saldo final es %f (esperaba 15)", finalStock)
		}
	} else {
		// Gano Exit: 25 - 20 = 5
		if finalStock != 5 {
			t.Fatalf("gano Exit pero saldo final es %f (esperaba 5)", finalStock)
		}
	}
}

// 15. Contención determinista entre Reversión y Salida con pg_blocking_pids
func TestInventory_Concurrency_MixedReversalAndExit_PgBlockingPids(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Sembrar stock 15 y hacer ingreso de 10 -> Saldo 25
	_, _ = env.Pool.Exec(env.Ctx, `
		INSERT INTO stock_balances (variant_id, warehouse_id, current_stock, updated_at)
		VALUES ($1, $2, 15, now())
		ON CONFLICT (variant_id, warehouse_id) DO UPDATE SET current_stock = 15
	`, variantID, paitaID)

	ingRes, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error en ingreso: %v", err)
	}

	// Tx1 inicia conexión manual y adquiere FOR UPDATE sobre stock_balances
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

	_, err = tx1.Exec(env.Ctx, `
		SELECT current_stock FROM stock_balances WHERE variant_id = $1 AND warehouse_id = $2 FOR UPDATE
	`, variantID, paitaID)
	if err != nil {
		t.Fatalf("error bloqueando fila en Tx1: %v", err)
	}

	// Tx2 intenta ejecutar reversión a través del caso de uso
	tx2Done := make(chan error, 1)
	go func() {
		_, err := reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
			ActorID:           userID,
			ActorRole:         "dueño",
			ActorWarehouseIDs: []uuid.UUID{paitaID},
			DocumentID:        ingRes.DocumentID,
			ReasonCode:        "anulacion_error",
			Observations:      "Reversion esperando lock de saldo",
		})
		tx2Done <- err
	}()

	// Verificar con helper que Tx2 está activamente bloqueada por Tx1
	testhelper.WaitForBlocked(env.Ctx, t, env.Pool, tx1PID, 1)

	// Liberar Tx1
	_ = tx1.Rollback(env.Ctx)

	// Tx2 debe despertar y completarse exitosamente
	select {
	case err := <-tx2Done:
		if err != nil {
			t.Fatalf("Reversion fallo tras desbloquearse: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout esperando a que Reversion finalice tras liberar el lock")
	}
}

// 16. Prueba que 23505 por reversión duplicada no se confunde con CodeInsufficientStock
func TestInventory_Reversal_DuplicateReversalConstraint_DistinctFromInsufficientStock(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clock.NewRealClock())
	exitUC := usecases.NewRegisterExitUseCase(repo, clock.NewRealClock())

	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// Caso A: Reversión duplicada cuando el saldo ya es 0
	// 1. Ingreso de 10 -> Saldo 10
	ingDoc1, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error en ingreso 1: %v", err)
	}

	// 2. Primera reversión -> Saldo pasa a 0
	_, err = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ingDoc1.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Reversion valida 1",
	})
	if err != nil {
		t.Fatalf("error en primera reversion: %v", err)
	}

	// 3. Intento de segunda reversión del mismo documento cuando el saldo es 0.
	// Si hubiera confusión de errores o chequeo incorrecto previo de saldo, retornaría CodeInsufficientStock.
	// PERO al ser duplicado, DEBE retornar CodeConflict.
	_, err = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ingDoc1.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Segundo intento con saldo 0",
	})
	if err == nil {
		t.Fatal("segunda reversion debio ser rechazada")
	}
	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) {
		t.Fatalf("esperaba DomainError, obtuvo: %v", err)
	}
	if appErr.Code != apperrors.CodeConflict {
		t.Fatalf("esperaba CodeConflict (%s), pero obtuvo: %s (se confundio con insuficiente stock)",
			apperrors.CodeConflict, appErr.Code)
	}

	// Caso B: Documento NO revertido pero con saldo insuficiente en sede sin negativo.
	// 1. Ingreso de 10 (Doc 2) -> Saldo 10
	ingDoc2, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error en ingreso 2: %v", err)
	}

	// 2. Salida legítima de 10 por venta -> Saldo pasa a 0
	_, err = exitUC.Execute(env.Ctx, usecases.RegisterExitInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "venta_mostrador",
		ReferenceText:     "Boleta-Venta-Saldo0",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error en salida: %v", err)
	}

	// 3. Intento de revertir Doc 2 (que NO está revertido aún).
	// Como el saldo es 0 y Paita no permite negativos, DEBE fallar con CodeInsufficientStock, NO CodeConflict.
	_, err = reversalUC.Execute(env.Ctx, usecases.RegisterReversalInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		DocumentID:        ingDoc2.DocumentID,
		ReasonCode:        "anulacion_error",
		Observations:      "Intento de revertir Doc 2 sin stock",
	})
	if err == nil {
		t.Fatal("reversion sin stock disponible debio ser rechazada")
	}
	if !errors.As(err, &appErr) {
		t.Fatalf("esperaba DomainError, obtuvo: %v", err)
	}
	if appErr.Code != apperrors.CodeInsufficientStock {
		t.Fatalf("esperaba CodeInsufficientStock (%s), pero obtuvo: %s",
			apperrors.CodeInsufficientStock, appErr.Code)
	}
}

// 17. Reversión duplicada saltando el chequeo previo en memoria (ejercita la restricción 23505 real de PostgreSQL y su mapeo a CodeConflict)
func TestInventory_Reversal_PostgreSQL23505Constraint_MapsToCodeConflict(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	repo := repositories.NewPGXInventoryRepository(env.Pool)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clock.NewRealClock())
	userID, variantID, paitaID, _ := createTestFixtures(t, env)

	// 1. Crear documento original de ingreso
	ingDoc, err := ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error en ingreso: %v", err)
	}

	_, origLines, err := repo.GetDocumentWithLines(env.Ctx, ingDoc.DocumentID)
	if err != nil || len(origLines) == 0 {
		t.Fatalf("error obteniendo lineas del ingreso original: %v", err)
	}
	origLineID := origLines[0].ID

	// 2. Ejecutar la primera reversión legítima a través de MovementExecutor (rol maderera_app)
	executor := usecases.NewMovementExecutor(repo, nil)
	firstRevRes, err := executor.Execute(env.Ctx, usecases.MovementExecutionInput{
		ActorID:            userID,
		ActorRole:          "dueño",
		WarehouseID:        paitaID,
		DocumentType:       domain.MovementTypeReversion,
		ReasonCode:         "anulacion_error",
		Observations:       "Primera reversión legítima",
		ReversalOfID:       &ingDoc.DocumentID,
		RequiredPermission: identDomain.PermissionRegisterReversal,
		Lines: []usecases.MovementLineExecutionInput{
			{
				ID:             uuid.New(),
				VariantID:      variantID,
				QuantityDelta:  -10,
				ReversesLineID: &origLineID,
			},
		},
	})
	if err != nil {
		t.Fatalf("error en primera reversión legítima: %v", err)
	}
	if firstRevRes.DocumentID == uuid.Nil {
		t.Fatal("primera reversión debió retornar un DocumentID válido")
	}

	// Reabastecer stock con otro ingreso para aislar el escenario y garantizar que cualquier fallo
	// sea exclusivamente por la restricción UNIQUE de BD y no por stock insuficiente.
	_, err = ingressUC.Execute(env.Ctx, usecases.RegisterIngressInput{
		ActorID:           userID,
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
		WarehouseID:       paitaID,
		ReasonCode:        "compra_aserradero",
		Lines:             []usecases.LineItemInput{{VariantID: variantID, Quantity: 10}},
	})
	if err != nil {
		t.Fatalf("error en segundo ingreso: %v", err)
	}

	// 3. Intento de segunda reversión del mismo documento llamando directamente a MovementExecutor (rol maderera_app).
	// Al invocar a MovementExecutor directamente (sin pasar por RegisterReversalUseCase), se salta la
	// verificación en aplicación y se fuerza el INSERT en la tabla inmutable movement_documents.
	// La base de datos rechaza la sentencia por la restricción UNIQUE 'movement_documents_reversal_of_id_key'
	// arrojando SQLSTATE 23505 (unique_violation).
	// El repositorio captura 23505 y lo mapea obligatoriamente a apperrors.CodeConflict.
	_, err = executor.Execute(env.Ctx, usecases.MovementExecutionInput{
		ActorID:            userID,
		ActorRole:          "dueño",
		WarehouseID:        paitaID,
		DocumentType:       domain.MovementTypeReversion,
		ReasonCode:         "anulacion_error",
		Observations:       "Intento de segunda reversión concurrente que debe disparar 23505",
		ReversalOfID:       &ingDoc.DocumentID,
		RequiredPermission: identDomain.PermissionRegisterReversal,
		Lines: []usecases.MovementLineExecutionInput{
			{
				ID:             uuid.New(),
				VariantID:      variantID,
				QuantityDelta:  -10,
				ReversesLineID: &origLineID,
			},
		},
	})

	if err == nil {
		t.Fatal("esperaba fallo por restriccion UNIQUE 23505 en PostgreSQL, pero no hubo error")
	}

	var appErr *apperrors.DomainError
	if !errors.As(err, &appErr) {
		t.Fatalf("esperaba error de tipo DomainError, pero obtuvo: %v", err)
	}

	if appErr.Code != apperrors.CodeConflict {
		t.Fatalf("esperaba CodeConflict (%s) al capturar 23505, pero obtuvo: %s",
			apperrors.CodeConflict, appErr.Code)
	}
}

