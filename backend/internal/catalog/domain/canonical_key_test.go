package domain_test

import (
	"encoding/json"
	"testing"

	"maderera/backend/internal/catalog/domain"
)

func TestCanonicalKey_TablonRealExample(t *testing.T) {
	// Definiciones para Tablón
	unitIn := "in"
	unitFt := "ft"
	defs := []domain.AttributeDefinition{
		{AttributeCode: "especie", Name: "Especie", DataType: domain.DataTypeText, IsRequired: true},
		{AttributeCode: "calidad", Name: "Calidad", DataType: domain.DataTypeEnum, IsRequired: true, Options: json.RawMessage(`["comercial", "selecta"]`)},
		{AttributeCode: "espesor", Name: "Espesor", DataType: domain.DataTypeNumber, IsRequired: true, CanonicalUnit: &unitIn},
		{AttributeCode: "ancho", Name: "Ancho", DataType: domain.DataTypeNumber, IsRequired: true, CanonicalUnit: &unitIn},
		{AttributeCode: "largo", Name: "Largo", DataType: domain.DataTypeNumber, IsRequired: true, CanonicalUnit: &unitFt},
	}

	attrs := map[string]any{
		"largo":   "10.0",
		"espesor": 2,
		"ancho":   "8",
		"especie": "  Tornillo  ",
		"calidad": "COMERCIAL",
	}

	canonicalKey, normalized, err := domain.BuildCanonicalKey(attrs, defs)
	if err != nil {
		t.Fatalf("error inesperado generando clave canónica: %v", err)
	}

	expectedKey := `{"ancho":"8","calidad":"comercial","especie":"tornillo","espesor":"2","largo":"10"}`
	if canonicalKey != expectedKey {
		t.Errorf("clave canónica no coincide.\nEsperada: %s\nObtenida: %s", expectedKey, canonicalKey)
	}

	if normalized["especie"] != "tornillo" || normalized["calidad"] != "comercial" || normalized["espesor"] != "2" {
		t.Errorf("atributos normalizados incorrectos: %+v", normalized)
	}
}

func TestCanonicalKey_AccentsAndSpanishCharacters(t *testing.T) {
	defs := []domain.AttributeDefinition{
		{AttributeCode: "especie", Name: "Especie", DataType: domain.DataTypeText, IsRequired: true},
	}

	cases := []struct {
		input    string
		expected string
	}{
		{input: "  CAÑA BRAVA  ", expected: "caña brava"},
		{input: "  Cedro de la Selva  ", expected: "cedro de la selva"},
		{input: "ÁRBOL   CACHIMBO", expected: "árbol cachimbo"},
		{input: "ÑANDUBAY", expected: "ñandubay"},
	}

	for _, tc := range cases {
		attrs := map[string]any{"especie": tc.input}
		key, norm, err := domain.BuildCanonicalKey(attrs, defs)
		if err != nil {
			t.Fatalf("error procesando '%s': %v", tc.input, err)
		}
		if norm["especie"] != tc.expected {
			t.Errorf("esperado '%s', obtenido '%s'", tc.expected, norm["especie"])
		}
		expectedJSON := `{"especie":"` + tc.expected + `"}`
		if key != expectedJSON {
			t.Errorf("clave esperada '%s', obtenida '%s'", expectedJSON, key)
		}
	}
}

func TestCanonicalKey_NumericNormalization(t *testing.T) {
	unit := "in"
	defs := []domain.AttributeDefinition{
		{AttributeCode: "espesor", Name: "Espesor", DataType: domain.DataTypeNumber, IsRequired: true, CanonicalUnit: &unit},
	}

	cases := []struct {
		input    any
		expected string
	}{
		{input: "2.000", expected: "2"},
		{input: 2.0, expected: "2"},
		{input: 2, expected: "2"},
		{input: "2.500", expected: "2.5"},
		{input: 2.5, expected: "2.5"},
		{input: "0.75", expected: "0.75"},
		{input: "1.250", expected: "1.25"},
	}

	for _, tc := range cases {
		attrs := map[string]any{"espesor": tc.input}
		_, norm, err := domain.BuildCanonicalKey(attrs, defs)
		if err != nil {
			t.Fatalf("error con input %v: %v", tc.input, err)
		}
		if norm["espesor"] != tc.expected {
			t.Errorf("con input %v, esperado %s, obtenido %s", tc.input, tc.expected, norm["espesor"])
		}
	}
}

func TestCanonicalKey_RejectsMissingRequiredOrInvalidEnum(t *testing.T) {
	defs := []domain.AttributeDefinition{
		{AttributeCode: "especie", Name: "Especie", DataType: domain.DataTypeText, IsRequired: true},
		{AttributeCode: "calidad", Name: "Calidad", DataType: domain.DataTypeEnum, IsRequired: true, Options: json.RawMessage(`["comercial", "selecta"]`)},
	}

	// Caso 1: falta obligatorio
	_, _, err := domain.BuildCanonicalKey(map[string]any{"calidad": "comercial"}, defs)
	if err == nil {
		t.Error("debe rechazar cuando falta atributo obligatorio 'especie'")
	}

	// Caso 2: enum fuera de opciones
	_, _, err = domain.BuildCanonicalKey(map[string]any{"especie": "roble", "calidad": "primera"}, defs)
	if err == nil {
		t.Error("debe rechazar opción de enum no permitida 'primera'")
	}
}

func TestCanonicalKey_UnitConversionToCanonical(t *testing.T) {
	unitMM := "mm"
	unitIn := "in"
	unitFt := "ft"
	unitM := "m"
	unitCM := "cm"

	defs := []domain.AttributeDefinition{
		{
			AttributeCode: "espesor",
			Name:          "Espesor",
			DataType:      domain.DataTypeNumber,
			IsRequired:    true,
			Unit:          &unitMM,
			CanonicalUnit: &unitIn,
		},
		{
			AttributeCode: "largo",
			Name:          "Largo",
			DataType:      domain.DataTypeNumber,
			IsRequired:    true,
			Unit:          &unitIn,
			CanonicalUnit: &unitFt,
		},
		{
			AttributeCode: "ancho",
			Name:          "Ancho",
			DataType:      domain.DataTypeNumber,
			IsRequired:    true,
			Unit:          &unitCM,
			CanonicalUnit: &unitM,
		},
	}

	attrs := map[string]any{
		"espesor": "50.8", // 50.8 mm -> 2 in
		"largo":   "24",   // 24 in -> 2 ft
		"ancho":   "150",  // 150 cm -> 1.5 m
	}

	key, norm, err := domain.BuildCanonicalKey(attrs, defs)
	if err != nil {
		t.Fatalf("error inesperado en BuildCanonicalKey con conversión de unidad: %v", err)
	}

	if norm["espesor"] != "2" {
		t.Errorf("conversión 50.8 mm -> in esperada '2', obtenida '%s'", norm["espesor"])
	}
	if norm["largo"] != "2" {
		t.Errorf("conversión 24 in -> ft esperada '2', obtenida '%s'", norm["largo"])
	}
	if norm["ancho"] != "1.5" {
		t.Errorf("conversión 150 cm -> m esperada '1.5', obtenida '%s'", norm["ancho"])
	}

	expectedKey := `{"ancho":"1.5","espesor":"2","largo":"2"}`
	if key != expectedKey {
		t.Errorf("clave canónica esperada '%s', obtenida '%s'", expectedKey, key)
	}
}
