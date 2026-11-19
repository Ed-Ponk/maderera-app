package domain_test

import (
	"bytes"
	"errors"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/inventory/domain"
)

func TestMovementDocument_Validation(t *testing.T) {
	warehouseID := uuid.New()
	userID := uuid.New()

	t.Run("valido para ingreso basico", func(t *testing.T) {
		doc := domain.MovementDocument{
			ID:           uuid.New(),
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			UserID:       userID,
		}
		if err := doc.Validate(nil); err != nil {
			t.Fatalf("documento debio ser valido: %v", err)
		}
	})

	t.Run("rechaza sede vacia", func(t *testing.T) {
		doc := domain.MovementDocument{
			DocumentType: domain.MovementTypeIngreso,
			UserID:       userID,
		}
		if !errors.Is(doc.Validate(nil), domain.ErrEmptyWarehouseID) {
			t.Errorf("esperaba ErrEmptyWarehouseID, obtuvo: %v", doc.Validate(nil))
		}
	})

	t.Run("rechaza tipo invalido", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementType("inventado"),
			UserID:       userID,
		}
		if !errors.Is(doc.Validate(nil), domain.ErrInvalidMovementType) {
			t.Errorf("esperaba ErrInvalidMovementType, obtuvo: %v", doc.Validate(nil))
		}
	})

	t.Run("rechaza proveedor que excede 150 caracteres", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			UserID:       userID,
			Supplier:     strings.Repeat("A", 151),
		}
		if !errors.Is(doc.Validate(nil), domain.ErrSupplierTooLong) {
			t.Errorf("esperaba ErrSupplierTooLong, obtuvo: %v", doc.Validate(nil))
		}
	})

	t.Run("rechaza texto de referencia que excede 255 caracteres", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:   warehouseID,
			DocumentType:  domain.MovementTypeIngreso,
			UserID:        userID,
			ReferenceText: strings.Repeat("B", 256),
		}
		if !errors.Is(doc.Validate(nil), domain.ErrReferenceTextTooLong) {
			t.Errorf("esperaba ErrReferenceTextTooLong, obtuvo: %v", doc.Validate(nil))
		}
	})

	t.Run("rechaza observaciones que exceden 2000 caracteres", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			UserID:       userID,
			Observations: strings.Repeat("C", 2001),
		}
		if !errors.Is(doc.Validate(nil), domain.ErrObservationTooLong) {
			t.Errorf("esperaba ErrObservationTooLong, obtuvo: %v", doc.Validate(nil))
		}
	})

	t.Run("valida invocacion a MovementReason.Validate", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			UserID:       userID,
		}

		// Motivo con ID nil
		rInvalidID := &domain.MovementReason{
			ID:        uuid.Nil,
			Code:      "compra",
			Name:      "Compra",
			AppliesTo: domain.MovementTypeIngreso,
			IsActive:  true,
		}
		if !errors.Is(doc.Validate(rInvalidID), domain.ErrEmptyReasonID) {
			t.Errorf("esperaba ErrEmptyReasonID, obtuvo: %v", doc.Validate(rInvalidID))
		}

		// Motivo con Código vacío
		rInvalidCode := &domain.MovementReason{
			ID:        uuid.New(),
			Code:      "",
			Name:      "Compra",
			AppliesTo: domain.MovementTypeIngreso,
			IsActive:  true,
		}
		if !errors.Is(doc.Validate(rInvalidCode), domain.ErrEmptyReasonCode) {
			t.Errorf("esperaba ErrEmptyReasonCode, obtuvo: %v", doc.Validate(rInvalidCode))
		}

		// Motivo con Nombre vacío
		rInvalidName := &domain.MovementReason{
			ID:        uuid.New(),
			Code:      "compra",
			Name:      "",
			AppliesTo: domain.MovementTypeIngreso,
			IsActive:  true,
		}
		if !errors.Is(doc.Validate(rInvalidName), domain.ErrEmptyReasonName) {
			t.Errorf("esperaba ErrEmptyReasonName, obtuvo: %v", doc.Validate(rInvalidName))
		}
	})

	t.Run("valida is_active del motivo", func(t *testing.T) {
		rInactive := &domain.MovementReason{
			ID:        uuid.New(),
			Code:      "antiguo_motivo",
			Name:      "Motivo Desactivado",
			AppliesTo: domain.MovementTypeIngreso,
			IsActive:  false, // Inactivo
		}
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			UserID:       userID,
		}
		if !errors.Is(doc.Validate(rInactive), domain.ErrInactiveReason) {
			t.Errorf("esperaba ErrInactiveReason al usar motivo inactivo, obtuvo: %v", doc.Validate(rInactive))
		}
	})

	t.Run("valida applies_to del motivo contra el tipo de documento", func(t *testing.T) {
		reasonIngreso := &domain.MovementReason{
			ID:        uuid.New(),
			Code:      "compra_local",
			Name:      "Compra Local",
			AppliesTo: domain.MovementTypeIngreso,
			IsActive:  true,
		}

		// Documento de salida con motivo de ingreso -> debe rechazarse con ErrReasonNotApplicable
		docSalida := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeSalida,
			UserID:       userID,
		}
		if !errors.Is(docSalida.Validate(reasonIngreso), domain.ErrReasonNotApplicable) {
			t.Errorf("esperaba ErrReasonNotApplicable al asociar motivo de ingreso a salida, obtuvo: %v", docSalida.Validate(reasonIngreso))
		}

		// Documento de ingreso con motivo de ingreso -> debe permitirse
		docIngreso := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			UserID:       userID,
		}
		if err := docIngreso.Validate(reasonIngreso); err != nil {
			t.Errorf("debio permitir motivo correspondiente al tipo de documento: %v", err)
		}
	})

	t.Run("exige observacion si el motivo lo requiere", func(t *testing.T) {
		reason := &domain.MovementReason{
			ID:                  uuid.New(),
			Code:                "consumo_interno",
			Name:                "Consumo Interno",
			RequiresObservation: true,
			AppliesTo:           domain.MovementTypeSalida,
			IsActive:            true,
		}
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeSalida,
			UserID:       userID,
			Observations: "   ", // vacio
		}
		if !errors.Is(doc.Validate(reason), domain.ErrObservationRequired) {
			t.Errorf("esperaba ErrObservationRequired, obtuvo: %v", doc.Validate(reason))
		}

		doc.Observations = "Uso para reparar oficina"
		if err := doc.Validate(reason); err != nil {
			t.Errorf("debio ser valido con observacion: %v", err)
		}
	})

	t.Run("exige referencia segun requires_reference configurable", func(t *testing.T) {
		reasonWithRef := &domain.MovementReason{
			ID:                uuid.New(),
			Code:              "venta_mostrador",
			Name:              "Venta Mostrador",
			RequiresReference: true,
			AppliesTo:         domain.MovementTypeSalida,
			IsActive:          true,
		}
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeSalida,
			UserID:       userID,
		}
		if !errors.Is(doc.Validate(reasonWithRef), domain.ErrReferenceRequired) {
			t.Errorf("esperaba ErrReferenceRequired, obtuvo: %v", doc.Validate(reasonWithRef))
		}

		doc.ReferenceText = "Boleta B001-492"
		if err := doc.Validate(reasonWithRef); err != nil {
			t.Errorf("debio ser valido con referencia: %v", err)
		}

		// Motivo sin requires_reference -> no debe exigir referencia
		reasonNoRef := &domain.MovementReason{
			ID:                uuid.New(),
			Code:              "ajuste_merma",
			Name:              "Merma",
			RequiresReference: false,
			AppliesTo:         domain.MovementTypeSalida,
			IsActive:          true,
		}
		docSinRef := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeSalida,
			UserID:       userID,
		}
		if err := docSinRef.Validate(reasonNoRef); err != nil {
			t.Errorf("no debio exigir referencia si requires_reference es false: %v", err)
		}
	})

	t.Run("exige documento original en reversion", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeReversion,
			UserID:       userID,
		}
		if !errors.Is(doc.Validate(nil), domain.ErrMissingReversalTarget) {
			t.Errorf("esperaba ErrMissingReversalTarget, obtuvo: %v", doc.Validate(nil))
		}

		origID := uuid.New()
		doc.ReversalOfID = &origID
		if err := doc.Validate(nil); err != nil {
			t.Errorf("debio ser valido con ReversalOfID: %v", err)
		}

		nilUUID := uuid.Nil
		doc.ReversalOfID = &nilUUID
		if !errors.Is(doc.Validate(nil), domain.ErrMissingReversalTarget) {
			t.Errorf("esperaba ErrMissingReversalTarget cuando ReversalOfID apunta a uuid.Nil, obtuvo: %v", doc.Validate(nil))
		}
	})

	t.Run("rechaza user_id vacio", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeIngreso,
			UserID:       uuid.Nil,
		}
		if !errors.Is(doc.Validate(nil), domain.ErrEmptyUserID) {
			t.Errorf("esperaba ErrEmptyUserID, obtuvo: %v", doc.Validate(nil))
		}
	})
}

func TestMovementLine_Validation(t *testing.T) {
	docWarehouseID := uuid.New()
	variantID := uuid.New()

	docIngreso := &domain.MovementDocument{
		WarehouseID:  docWarehouseID,
		DocumentType: domain.MovementTypeIngreso,
	}

	docSalida := &domain.MovementDocument{
		WarehouseID:  docWarehouseID,
		DocumentType: domain.MovementTypeSalida,
	}

	docReversion := &domain.MovementDocument{
		WarehouseID:  docWarehouseID,
		DocumentType: domain.MovementTypeReversion,
	}

	t.Run("rechaza delta cero", func(t *testing.T) {
		line := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   docWarehouseID,
			QuantityDelta: 0,
		}
		if !errors.Is(line.Validate(docIngreso), domain.ErrZeroQuantityDelta) {
			t.Errorf("esperaba ErrZeroQuantityDelta, obtuvo: %v", line.Validate(docIngreso))
		}
	})

	t.Run("rechaza discrepancia de sede en documento local", func(t *testing.T) {
		line := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   uuid.New(), // Sede distinta a docIngreso
			QuantityDelta: 10,
		}
		if !errors.Is(line.Validate(docIngreso), domain.ErrWarehouseMismatch) {
			t.Errorf("esperaba ErrWarehouseMismatch, obtuvo: %v", line.Validate(docIngreso))
		}
	})

	t.Run("permite discrepancia de sede en transferencia", func(t *testing.T) {
		docTransferencia := &domain.MovementDocument{
			WarehouseID:  docWarehouseID,
			DocumentType: domain.MovementTypeTransferencia,
		}
		line := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   uuid.New(), // Sede destino
			QuantityDelta: 10,
		}
		if err := line.Validate(docTransferencia); err != nil {
			t.Errorf("transferencia debe permitir sedes distintas: %v", err)
		}
	})

	t.Run("valida coherencia de signos segun tipo", func(t *testing.T) {
		lineNegativa := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   docWarehouseID,
			QuantityDelta: -5,
		}
		if !errors.Is(lineNegativa.Validate(docIngreso), domain.ErrPositiveDeltaRequired) {
			t.Errorf("ingreso debio rechazar delta negativo con ErrPositiveDeltaRequired, obtuvo: %v", lineNegativa.Validate(docIngreso))
		}

		linePositiva := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   docWarehouseID,
			QuantityDelta: 5,
		}
		if !errors.Is(linePositiva.Validate(docSalida), domain.ErrNegativeDeltaRequired) {
			t.Errorf("salida debio rechazar delta positivo con ErrNegativeDeltaRequired, obtuvo: %v", linePositiva.Validate(docSalida))
		}
	})

	t.Run("reversion exige ReversesLineID y no-reversion lo prohibe", func(t *testing.T) {
		targetID := uuid.New()

		// 1. Reversión sin ReversesLineID -> error
		lineRevSinTarget := domain.MovementLine{
			VariantID:      variantID,
			WarehouseID:    docWarehouseID,
			QuantityDelta:  10,
			ReversesLineID: nil,
		}
		if !errors.Is(lineRevSinTarget.Validate(docReversion), domain.ErrReversionLineRequiresTarget) {
			t.Errorf("reversion sin ReversesLineID debio fallar con ErrReversionLineRequiresTarget, obtuvo: %v", lineRevSinTarget.Validate(docReversion))
		}

		// 2. Reversión con ReversesLineID -> éxito
		lineRevConTarget := domain.MovementLine{
			VariantID:      variantID,
			WarehouseID:    docWarehouseID,
			QuantityDelta:  10,
			ReversesLineID: &targetID,
		}
		if err := lineRevConTarget.Validate(docReversion); err != nil {
			t.Errorf("reversion con ReversesLineID debio ser valida: %v", err)
		}

		// 3. Documento normal (Ingreso) con ReversesLineID -> error
		lineNormalConTarget := domain.MovementLine{
			VariantID:      variantID,
			WarehouseID:    docWarehouseID,
			QuantityDelta:  10,
			ReversesLineID: &targetID,
		}
		if !errors.Is(lineNormalConTarget.Validate(docIngreso), domain.ErrNonReversionLineCannotHaveTarget) {
			t.Errorf("ingreso con ReversesLineID debio fallar con ErrNonReversionLineCannotHaveTarget, obtuvo: %v", lineNormalConTarget.Validate(docIngreso))
		}
	})

	t.Run("regla de salida sin stock: exige observacion y aplica solo a salidas", func(t *testing.T) {
		// 1. IsUnstockedExit en documento de ingreso -> prohibido
		lineUnstockedEnIngreso := domain.MovementLine{
			VariantID:       variantID,
			WarehouseID:     docWarehouseID,
			QuantityDelta:   10,
			IsUnstockedExit: true,
		}
		if !errors.Is(lineUnstockedEnIngreso.Validate(docIngreso), domain.ErrUnstockedExitMustBeSalida) {
			t.Errorf("unstocked exit en ingreso debio fallar con ErrUnstockedExitMustBeSalida, obtuvo: %v", lineUnstockedEnIngreso.Validate(docIngreso))
		}

		// 2. IsUnstockedExit en salida sin observacion -> prohibido
		docSalidaSinObs := &domain.MovementDocument{
			WarehouseID:  docWarehouseID,
			DocumentType: domain.MovementTypeSalida,
			Observations: "",
		}
		lineUnstocked := domain.MovementLine{
			VariantID:       variantID,
			WarehouseID:     docWarehouseID,
			QuantityDelta:   -5,
			IsUnstockedExit: true,
		}
		if !errors.Is(lineUnstocked.Validate(docSalidaSinObs), domain.ErrUnstockedExitRequiresObservation) {
			t.Errorf("unstocked exit sin observaciones debio fallar con ErrUnstockedExitRequiresObservation, obtuvo: %v", lineUnstocked.Validate(docSalidaSinObs))
		}

		// 3. IsUnstockedExit en salida con observacion explicita -> valido
		docSalidaConObs := &domain.MovementDocument{
			WarehouseID:  docWarehouseID,
			DocumentType: domain.MovementTypeSalida,
			Observations: "Venta autorizada sin stock fisico inmediato por administracion",
		}
		if err := lineUnstocked.Validate(docSalidaConObs); err != nil {
			t.Errorf("unstocked exit con observacion debio ser valido: %v", err)
		}
	})

	t.Run("MarkIfUnstocked marca correctamente o rechaza segun allowNegative", func(t *testing.T) {
		line := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   docWarehouseID,
			QuantityDelta: -10,
		}

		// Caso A: stock inicial 4, salida 10 -> déficit de -6; allowNegative = false -> ErrInsufficientStock
		newStock, err := line.MarkIfUnstocked(4, false)
		if !errors.Is(err, domain.ErrInsufficientStock) {
			t.Errorf("esperaba ErrInsufficientStock con allowNegative false, obtuvo: %v", err)
		}
		if newStock != 4 {
			t.Errorf("saldo no debio mutar ante error, obtenido: %d", newStock)
		}
		if line.IsUnstockedExit {
			t.Error("IsUnstockedExit no debio marcarse si la operacion fue rechazada")
		}

		// Caso B: stock inicial 4, salida 10 -> déficit de -6; allowNegative = true -> marca IsUnstockedExit = true
		newStock, err = line.MarkIfUnstocked(4, true)
		if err != nil {
			t.Fatalf("MarkIfUnstocked debio permitir salida sin stock con allowNegative true: %v", err)
		}
		if newStock != -6 {
			t.Errorf("esperaba saldo resultante -6, obtuvo: %d", newStock)
		}
		if !line.IsUnstockedExit {
			t.Error("IsUnstockedExit debio marcarse como true")
		}

		// Caso C: stock inicial 15, salida 10 -> saldo restante 5 (positivo); IsUnstockedExit no se marca
		lineNormal := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   docWarehouseID,
			QuantityDelta: -10,
		}
		newStock, err = lineNormal.MarkIfUnstocked(15, false)
		if err != nil {
			t.Fatalf("salida con saldo suficiente no debe fallar: %v", err)
		}
		if newStock != 5 {
			t.Errorf("esperaba saldo restante 5, obtuvo: %d", newStock)
		}
		if lineNormal.IsUnstockedExit {
			t.Error("salida con saldo suficiente no debe marcarse como IsUnstockedExit")
		}
	})

	t.Run("MarkUnstockedLines evalua multiples lineas de una misma variante", func(t *testing.T) {
		// Stock inicial = 10
		// Linea 1: salida de 6 -> saldo baja a 4 (cubierto -> IsUnstockedExit = false)
		// Linea 2: salida de 8 -> saldo baja a -4 (cae en déficit -> IsUnstockedExit = true)
		// Linea 3: salida de 5 -> saldo baja a -9 (continua en déficit -> IsUnstockedExit = true)
		line1 := &domain.MovementLine{VariantID: variantID, WarehouseID: docWarehouseID, QuantityDelta: -6}
		line2 := &domain.MovementLine{VariantID: variantID, WarehouseID: docWarehouseID, QuantityDelta: -8}
		line3 := &domain.MovementLine{VariantID: variantID, WarehouseID: docWarehouseID, QuantityDelta: -5}

		lines := []*domain.MovementLine{line1, line2, line3}

		finalStock, err := domain.MarkUnstockedLines(lines, 10, true)
		if err != nil {
			t.Fatalf("error evaluando lineas sin stock: %v", err)
		}
		if finalStock != -9 {
			t.Errorf("esperaba saldo final -9, obtuvo: %d", finalStock)
		}

		if line1.IsUnstockedExit {
			t.Error("linea 1 fue cubierta por los 10 iniciales; NO debe marcarse IsUnstockedExit")
		}
		if !line2.IsUnstockedExit {
			t.Error("linea 2 rompio a negativo (-4); DEBE marcarse IsUnstockedExit")
		}
		if !line3.IsUnstockedExit {
			t.Error("linea 3 opero cuando ya habia deficit (-9); DEBE marcarse IsUnstockedExit")
		}
	})
}

func TestMovementLine_ReversionValidation(t *testing.T) {
	variantID := uuid.New()
	warehouseID := uuid.New()

	origLine := &domain.MovementLine{
		ID:            uuid.New(),
		VariantID:     variantID,
		WarehouseID:   warehouseID,
		QuantityDelta: 30,
	}

	t.Run("valida delta opuesto exacto y misma entidad", func(t *testing.T) {
		revLine := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   warehouseID,
			QuantityDelta: -30,
		}
		if err := revLine.ValidateReversion(origLine); err != nil {
			t.Fatalf("debio ser reversion valida: %v", err)
		}
	})

	t.Run("rechaza variante distinta", func(t *testing.T) {
		revLine := domain.MovementLine{
			VariantID:     uuid.New(),
			WarehouseID:   warehouseID,
			QuantityDelta: -30,
		}
		if !errors.Is(revLine.ValidateReversion(origLine), domain.ErrMismatchedReversionVariant) {
			t.Errorf("esperaba ErrMismatchedReversionVariant, obtuvo: %v", revLine.ValidateReversion(origLine))
		}
	})

	t.Run("rechaza sede distinta", func(t *testing.T) {
		revLine := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   uuid.New(),
			QuantityDelta: -30,
		}
		if !errors.Is(revLine.ValidateReversion(origLine), domain.ErrMismatchedReversionWarehouse) {
			t.Errorf("esperaba ErrMismatchedReversionWarehouse, obtuvo: %v", revLine.ValidateReversion(origLine))
		}
	})

	t.Run("rechaza delta que no sea el inverso exacto", func(t *testing.T) {
		revLine := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   warehouseID,
			QuantityDelta: -15, // Parcial
		}
		if !errors.Is(revLine.ValidateReversion(origLine), domain.ErrInvalidReversionDelta) {
			t.Errorf("esperaba ErrInvalidReversionDelta, obtuvo: %v", revLine.ValidateReversion(origLine))
		}
	})

	t.Run("rechaza linea original nula", func(t *testing.T) {
		revLine := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   warehouseID,
			QuantityDelta: -30,
		}
		if !errors.Is(revLine.ValidateReversion(nil), domain.ErrNilOriginalLine) {
			t.Errorf("esperaba ErrNilOriginalLine, obtuvo: %v", revLine.ValidateReversion(nil))
		}
	})
}

func TestConsolidateLines_AndCanonicalLockOrder(t *testing.T) {
	vA := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	vB := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	wPaita := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	wTalara := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")

	lines := []domain.MovementLine{
		{VariantID: vB, WarehouseID: wTalara, QuantityDelta: 5},
		{VariantID: vA, WarehouseID: wPaita, QuantityDelta: 10},
		{VariantID: vB, WarehouseID: wTalara, QuantityDelta: 15},
		{VariantID: vA, WarehouseID: wTalara, QuantityDelta: 7},
		{VariantID: vA, WarehouseID: wPaita, QuantityDelta: -2},
	}

	consolidated, keys, err := domain.ConsolidateLines(lines)
	if err != nil {
		t.Fatalf("error consolidando lineas: %v", err)
	}

	if len(consolidated) != 3 {
		t.Fatalf("esperaba 3 claves unicas consolidadas, obtuvo: %d", len(consolidated))
	}

	keyAPaita := domain.StockKey{VariantID: vA, WarehouseID: wPaita}
	if consolidated[keyAPaita] != 8 {
		t.Errorf("esperaba delta consolidado 8 para (vA, wPaita), obtuvo: %d", consolidated[keyAPaita])
	}

	keyATalara := domain.StockKey{VariantID: vA, WarehouseID: wTalara}
	if consolidated[keyATalara] != 7 {
		t.Errorf("esperaba delta consolidado 7 para (vA, wTalara), obtuvo: %d", consolidated[keyATalara])
	}

	keyBTalara := domain.StockKey{VariantID: vB, WarehouseID: wTalara}
	if consolidated[keyBTalara] != 20 {
		t.Errorf("esperaba delta consolidado 20 para (vB, wTalara), obtuvo: %d", consolidated[keyBTalara])
	}

	for i := 0; i < len(keys)-1; i++ {
		curr := keys[i]
		next := keys[i+1]

		cmpV := bytes.Compare(curr.VariantID[:], next.VariantID[:])
		if cmpV > 0 {
			t.Fatalf("violacion de orden canonico en variantes: %s debe ir antes que %s", curr.VariantID, next.VariantID)
		}
		if cmpV == 0 {
			cmpW := bytes.Compare(curr.WarehouseID[:], next.WarehouseID[:])
			if cmpW >= 0 {
				t.Fatalf("violacion de orden canonico en sedes: %s debe ir antes que %s", curr.WarehouseID, next.WarehouseID)
			}
		}
	}
}

func TestConsolidateLines_ZeroNetDeltaRejected(t *testing.T) {
	variantID := uuid.New()
	warehouseID := uuid.New()

	lines := []domain.MovementLine{
		{VariantID: variantID, WarehouseID: warehouseID, QuantityDelta: 10},
		{VariantID: variantID, WarehouseID: warehouseID, QuantityDelta: -10},
	}

	_, _, err := domain.ConsolidateLines(lines)
	if !errors.Is(err, domain.ErrZeroConsolidatedDelta) {
		t.Fatalf("esperaba ErrZeroConsolidatedDelta cuando la suma neta es cero, obtuvo: %v", err)
	}
}

func TestConsolidateLines_ErrorBranches(t *testing.T) {
	variantID := uuid.New()
	warehouseID := uuid.New()

	t.Run("rechaza linea con VariantID vacio", func(t *testing.T) {
		lines := []domain.MovementLine{
			{VariantID: uuid.Nil, WarehouseID: warehouseID, QuantityDelta: 5},
		}
		_, _, err := domain.ConsolidateLines(lines)
		if !errors.Is(err, domain.ErrEmptyVariantID) {
			t.Errorf("esperaba ErrEmptyVariantID, obtuvo: %v", err)
		}
	})

	t.Run("rechaza linea con WarehouseID vacio", func(t *testing.T) {
		lines := []domain.MovementLine{
			{VariantID: variantID, WarehouseID: uuid.Nil, QuantityDelta: 5},
		}
		_, _, err := domain.ConsolidateLines(lines)
		if !errors.Is(err, domain.ErrEmptyWarehouseID) {
			t.Errorf("esperaba ErrEmptyWarehouseID, obtuvo: %v", err)
		}
	})

	t.Run("rechaza linea con QuantityDelta cero", func(t *testing.T) {
		lines := []domain.MovementLine{
			{VariantID: variantID, WarehouseID: warehouseID, QuantityDelta: 0},
		}
		_, _, err := domain.ConsolidateLines(lines)
		if !errors.Is(err, domain.ErrZeroQuantityDelta) {
			t.Errorf("esperaba ErrZeroQuantityDelta, obtuvo: %v", err)
		}
	})
}

func TestVerifyAndApplyConsolidatedStock_NoPartialMutation(t *testing.T) {
	vA := uuid.New()
	vB := uuid.New()
	wPaita := uuid.New()
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

	keyA := domain.StockKey{VariantID: vA, WarehouseID: wPaita}
	keyB := domain.StockKey{VariantID: vB, WarehouseID: wPaita}

	// Balance A: saldo inicial 50 (suficiente para -10)
	balA, _ := domain.NewStockBalance(vA, wPaita, 50, now)
	// Balance B: saldo inicial 5 (insuficiente para -20)
	balB, _ := domain.NewStockBalance(vB, wPaita, 5, now)

	balances := map[domain.StockKey]*domain.StockBalance{
		keyA: balA,
		keyB: balB,
	}

	consolidated := map[domain.StockKey]int{
		keyA: -10, // Válido aisladamente
		keyB: -20, // Inválido aisladamente
	}

	err := domain.VerifyAndApplyConsolidatedStock(balances, consolidated, false, now)
	if !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("esperaba ErrInsufficientStock, obtuvo: %v", err)
	}

	// Invariante estricto: balA NO DEBE haber mutado a 40; debe seguir exactamente en 50
	if balA.CurrentStock != 50 {
		t.Fatalf("MUTACION PARCIAL DETECTADA: balA cambio a %d tras error en balB, debio permanecer en 50", balA.CurrentStock)
	}
	if balB.CurrentStock != 5 {
		t.Fatalf("balB no debio mutar ante error, obtenido: %d", balB.CurrentStock)
	}
}

func TestVerifyAndApplyConsolidatedStock_OverTotalNotPerLine(t *testing.T) {
	variantID := uuid.New()
	warehouseID := uuid.New()
	key := domain.StockKey{VariantID: variantID, WarehouseID: warehouseID}
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

	t.Run("evaluacion sobre el total consolidado permite movimiento que fallaria por linea aislada", func(t *testing.T) {
		balance, _ := domain.NewStockBalance(variantID, warehouseID, 8, now)
		balances := map[domain.StockKey]*domain.StockBalance{key: balance}

		// Total consolidado neto: -5 sobre saldo 8 -> deja 3
		consolidated := map[domain.StockKey]int{key: -5}

		err := domain.VerifyAndApplyConsolidatedStock(balances, consolidated, false, now)
		if err != nil {
			t.Fatalf("debio tener exito verificando sobre el delta neto consolidado (-5 sobre 8): %v", err)
		}
		if balance.CurrentStock != 3 {
			t.Errorf("esperaba saldo final 3, obtuvo: %d", balance.CurrentStock)
		}
	})

	t.Run("rechaza cuando el saldo inicial no cubre el delta neto consolidado", func(t *testing.T) {
		balance, _ := domain.NewStockBalance(variantID, warehouseID, 4, now)
		balances := map[domain.StockKey]*domain.StockBalance{key: balance}

		consolidated := map[domain.StockKey]int{key: -5}

		err := domain.VerifyAndApplyConsolidatedStock(balances, consolidated, false, now)
		if !errors.Is(err, domain.ErrInsufficientStock) {
			t.Fatalf("esperaba ErrInsufficientStock cuando el neto excede el saldo, obtuvo: %v", err)
		}
		if balance.CurrentStock != 4 {
			t.Errorf("saldo no debio mutar ante error, obtenido: %d", balance.CurrentStock)
		}
	})
}

func TestConsolidateLines_PropertyBased(t *testing.T) {
	// Se fija una semilla determinista conocida y reproducible para depuración
	const fixedSeed = int64(1731772800)
	const propertyIterations = 100

	t.Logf("Iniciando prueba de propiedades determinista: semilla fija=%d, iteraciones=%d", fixedSeed, propertyIterations)

	variants := []uuid.UUID{
		uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		uuid.MustParse("33333333-3333-3333-3333-333333333333"),
	}
	warehouses := []uuid.UUID{
		uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
		uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
	}

	r := rand.New(rand.NewSource(fixedSeed))

	t.Run("propiedad 1: conservacion algebraica de suma por clave", func(t *testing.T) {
		for iteration := 0; iteration < propertyIterations; iteration++ {
			numLines := r.Intn(30) + 10
			lines := make([]domain.MovementLine, 0, numLines)
			expectedSums := make(map[domain.StockKey]int)

			for i := 0; i < numLines; i++ {
				v := variants[r.Intn(len(variants))]
				w := warehouses[r.Intn(len(warehouses))]
				delta := r.Intn(100) + 1 // deltas positivos para evitar suma cero aleatoria en esta propiedad

				lines = append(lines, domain.MovementLine{
					VariantID:     v,
					WarehouseID:   w,
					QuantityDelta: delta,
				})
				expectedSums[domain.StockKey{VariantID: v, WarehouseID: w}] += delta
			}

			consolidated, _, err := domain.ConsolidateLines(lines)
			if err != nil {
				t.Fatalf("iteracion %d (semilla %d): error inesperado: %v", iteration, fixedSeed, err)
			}

			if len(consolidated) != len(expectedSums) {
				t.Fatalf("iteracion %d (semilla %d): cantidad de claves no coincide (%d vs %d)",
					iteration, fixedSeed, len(consolidated), len(expectedSums))
			}

			for key, expectedSum := range expectedSums {
				actualSum := consolidated[key]
				if actualSum != expectedSum {
					t.Fatalf("iteracion %d (semilla %d): suma no conservada para clave %v: esperado %d, obtenido %d",
						iteration, fixedSeed, key, expectedSum, actualSum)
				}
			}
		}
	})

	t.Run("propiedad 2: orden canonico determinista e independiente del orden de entrada", func(t *testing.T) {
		baseLines := []domain.MovementLine{
			{VariantID: variants[2], WarehouseID: warehouses[1], QuantityDelta: 10},
			{VariantID: variants[0], WarehouseID: warehouses[0], QuantityDelta: 15},
			{VariantID: variants[1], WarehouseID: warehouses[1], QuantityDelta: 20},
			{VariantID: variants[0], WarehouseID: warehouses[1], QuantityDelta: 5},
			{VariantID: variants[2], WarehouseID: warehouses[0], QuantityDelta: 8},
			{VariantID: variants[1], WarehouseID: warehouses[0], QuantityDelta: 12},
		}

		_, refKeys, err := domain.ConsolidateLines(baseLines)
		if err != nil {
			t.Fatalf("error consolidando base con semilla %d: %v", fixedSeed, err)
		}

		for p := 0; p < propertyIterations; p++ {
			shuffled := make([]domain.MovementLine, len(baseLines))
			copy(shuffled, baseLines)
			r.Shuffle(len(shuffled), func(i, j int) {
				shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
			})

			_, permKeys, err := domain.ConsolidateLines(shuffled)
			if err != nil {
				t.Fatalf("permutacion %d (semilla %d): error inesperado: %v", p, fixedSeed, err)
			}

			if len(permKeys) != len(refKeys) {
				t.Fatalf("permutacion %d (semilla %d): longitud de claves distinta", p, fixedSeed)
			}

			for i := range refKeys {
				if permKeys[i] != refKeys[i] {
					t.Fatalf("permutacion %d (semilla %d): orden discrepa en posicion %d: esperado %v, obtenido %v",
						p, fixedSeed, i, refKeys[i], permKeys[i])
				}
			}

			for i := 0; i < len(permKeys)-1; i++ {
				curr := permKeys[i]
				next := permKeys[i+1]
				cmpV := bytes.Compare(curr.VariantID[:], next.VariantID[:])
				if cmpV > 0 {
					t.Fatalf("violacion de orden de variante en permutacion %d (semilla %d)", p, fixedSeed)
				}
				if cmpV == 0 {
					cmpW := bytes.Compare(curr.WarehouseID[:], next.WarehouseID[:])
					if cmpW >= 0 {
						t.Fatalf("violacion de orden de sede en permutacion %d (semilla %d)", p, fixedSeed)
					}
				}
			}
		}
	})
}
