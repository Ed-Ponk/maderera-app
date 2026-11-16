package domain_test

import (
	"bytes"
	"testing"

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
		if err := doc.Validate(nil); err != domain.ErrEmptyWarehouseID {
			t.Errorf("esperaba ErrEmptyWarehouseID, obtuvo: %v", err)
		}
	})

	t.Run("rechaza tipo invalido", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementType("inventado"),
			UserID:       userID,
		}
		if err := doc.Validate(nil); err != domain.ErrInvalidMovementType {
			t.Errorf("esperaba ErrInvalidMovementType, obtuvo: %v", err)
		}
	})

	t.Run("exige observacion si el motivo lo requiere", func(t *testing.T) {
		reason := &domain.MovementReason{
			ID:                  uuid.New(),
			Code:                "consumo_interno",
			RequiresObservation: true,
			AppliesTo:           domain.MovementTypeSalida,
		}
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeSalida,
			UserID:       userID,
			Observations: "   ", // vacio
		}
		if err := doc.Validate(reason); err != domain.ErrObservationRequired {
			t.Errorf("esperaba ErrObservationRequired, obtuvo: %v", err)
		}

		doc.Observations = "Uso para reparar oficina"
		if err := doc.Validate(reason); err != nil {
			t.Errorf("debio ser valido con observacion: %v", err)
		}
	})

	t.Run("exige referencia de venta en mostrador", func(t *testing.T) {
		reason := &domain.MovementReason{
			ID:        uuid.New(),
			Code:      "venta_mostrador",
			AppliesTo: domain.MovementTypeSalida,
		}
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeSalida,
			UserID:       userID,
		}
		if err := doc.Validate(reason); err != domain.ErrReferenceRequired {
			t.Errorf("esperaba ErrReferenceRequired, obtuvo: %v", err)
		}

		doc.ReferenceText = "Boleta B001-492"
		if err := doc.Validate(reason); err != nil {
			t.Errorf("debio ser valido con referencia: %v", err)
		}
	})

	t.Run("exige documento original en reversion", func(t *testing.T) {
		doc := domain.MovementDocument{
			WarehouseID:  warehouseID,
			DocumentType: domain.MovementTypeReversion,
			UserID:       userID,
		}
		if err := doc.Validate(nil); err != domain.ErrMissingReversalTarget {
			t.Errorf("esperaba ErrMissingReversalTarget, obtuvo: %v", err)
		}

		origID := uuid.New()
		doc.ReversalOfID = &origID
		if err := doc.Validate(nil); err != nil {
			t.Errorf("debio ser valido con ReversalOfID: %v", err)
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

	t.Run("rechaza delta cero", func(t *testing.T) {
		line := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   docWarehouseID,
			QuantityDelta: 0,
		}
		if err := line.Validate(docIngreso); err != domain.ErrZeroQuantityDelta {
			t.Errorf("esperaba ErrZeroQuantityDelta, obtuvo: %v", err)
		}
	})

	t.Run("rechaza discrepancia de sede en documento local", func(t *testing.T) {
		line := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   uuid.New(), // Sede distinta a docIngreso
			QuantityDelta: 10,
		}
		if err := line.Validate(docIngreso); err != domain.ErrWarehouseMismatch {
			t.Errorf("esperaba ErrWarehouseMismatch, obtuvo: %v", err)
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
		if err := lineNegativa.Validate(docIngreso); err == nil {
			t.Error("ingreso debio rechazar delta negativo")
		}

		linePositiva := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   docWarehouseID,
			QuantityDelta: 5,
		}
		if err := linePositiva.Validate(docSalida); err == nil {
			t.Error("salida debio rechazar delta positivo")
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
		if err := revLine.ValidateReversion(origLine); err != domain.ErrMismatchedReversionVariant {
			t.Errorf("esperaba ErrMismatchedReversionVariant, obtuvo: %v", err)
		}
	})

	t.Run("rechaza sede distinta", func(t *testing.T) {
		revLine := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   uuid.New(),
			QuantityDelta: -30,
		}
		if err := revLine.ValidateReversion(origLine); err != domain.ErrMismatchedReversionWarehouse {
			t.Errorf("esperaba ErrMismatchedReversionWarehouse, obtuvo: %v", err)
		}
	})

	t.Run("rechaza delta que no sea el inverso exacto", func(t *testing.T) {
		revLine := domain.MovementLine{
			VariantID:     variantID,
			WarehouseID:   warehouseID,
			QuantityDelta: -15, // Parcial
		}
		if err := revLine.ValidateReversion(origLine); err != domain.ErrInvalidReversionDelta {
			t.Errorf("esperaba ErrInvalidReversionDelta, obtuvo: %v", err)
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
		{VariantID: vB, WarehouseID: wTalara, QuantityDelta: 15}, // Misma variante y sede: debe sumar 20
		{VariantID: vA, WarehouseID: wTalara, QuantityDelta: 7},
		{VariantID: vA, WarehouseID: wPaita, QuantityDelta: -2},  // Misma variante y sede: 10 - 2 = 8
	}

	consolidated, keys, err := domain.ConsolidateLines(lines)
	if err != nil {
		t.Fatalf("error consolidando lineas: %v", err)
	}

	// 1. Verificación de consolidación matemática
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

	// 2. Verificación de orden canónico estricto (variant_id ASC, luego warehouse_id ASC)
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
