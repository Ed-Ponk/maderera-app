package domain_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"testing"

	"maderera/backend/internal/inventory/domain"
)

func TestValidateAndParseUnitCost_BoundaryCases(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		expectErr error
		expected  string
	}{
		{
			name:     "Cero entero valido",
			input:    "0",
			expected: "0",
		},
		{
			name:     "Cero con 4 decimales valido",
			input:    "0.0000",
			expected: "0",
		},
		{
			name:     "Cuatro decimales exactos",
			input:    "12.3456",
			expected: "12.3456",
		},
		{
			name:     "Espacios alrededor recortados",
			input:    "  45.50  ",
			expected: "45.5",
		},
		{
			name:      "Cinco decimales rechazado",
			input:     "12.34567",
			expectErr: domain.ErrTooManyDecimalsCost,
		},
		{
			name:      "Negativo entero rechazado",
			input:     "-1",
			expectErr: domain.ErrNegativeCost,
		},
		{
			name:      "Negativo -5 rechazado",
			input:     "-5",
			expectErr: domain.ErrNegativeCost,
		},
		{
			name:      "Negativo decimal rechazado",
			input:     "-0.0001",
			expectErr: domain.ErrNegativeCost,
		},
		{
			name:      "Notacion cientifica positiva rechazada",
			input:     "1e3",
			expectErr: domain.ErrScientificCost,
		},
		{
			name:      "Notacion cientifica con mayuscula y exponente negativo rechazada",
			input:     "2.5E-2",
			expectErr: domain.ErrNegativeCost, // Contiene '-', detectado como negativo o cientifico
		},
		{
			name:      "Notacion cientifica mayuscula sin signo rechazada",
			input:     "1.5E2",
			expectErr: domain.ErrScientificCost,
		},
		{
			name:      "Coma decimal rechazada",
			input:     "10,50",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Signo positivo explicito rechazado",
			input:     "+10.50",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Texto alfabetico rechazado",
			input:     "abc",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Cadena vacia rechazada",
			input:     "",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Solo espacios rechazado",
			input:     "   ",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Fraccion 1/2 rechazada",
			input:     "1/2",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Hexadecimal 0x10 rechazado",
			input:     "0x10",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Separador guion bajo 1_000 rechazado",
			input:     "1_000",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Punto inicial .5 rechazado sin digito entero",
			input:     ".5",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Punto final 5. rechazado sin digitos decimales",
			input:     "5.",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Cadena vacia exacta rechazada",
			input:     "",
			expectErr: domain.ErrInvalidUnitCost,
		},
		{
			name:      "Exceso de digitos enteros mas de 10 rechazado",
			input:     "12345678901",
			expectErr: domain.ErrInvalidUnitCost,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ValidateAndParseUnitCost(tt.input)
			if tt.expectErr != nil {
				if err == nil {
					t.Fatalf("esperaba error %v pero fue nil", tt.expectErr)
				}
				if !errors.Is(err, tt.expectErr) {
					t.Fatalf("esperaba error %v, obtuvo %v", tt.expectErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			expRat, _ := new(big.Rat).SetString(tt.expected)
			if got.Cmp(expRat) != 0 {
				t.Fatalf("esperaba %v (%s), obtuvo %v (%s)", expRat, tt.expected, got, got.String())
			}
		})
	}
}

func TestValidateAndParseUnitCost_JSONUnquotedNumberRejection(t *testing.T) {
	// 1. En contratos JSON de la API, unit_cost se modela como string ("15.50") para preservar precisión.
	// Si un cliente envía un número plano sin comillas (15.50), json.Unmarshal falla con unmarshal error.
	type CostPayload struct {
		UnitCost string `json:"unit_cost"`
	}

	unquotedJSON := []byte(`{"unit_cost": 15.50}`)
	var payload CostPayload
	err := json.Unmarshal(unquotedJSON, &payload)
	if err == nil {
		t.Fatalf("se esperaba que json.Unmarshal fallara al recibir numero plano sin comillas, pero tuvo exito: %+v", payload)
	}

	// 2. Si se deserializa en un map o interface{} y se intenta convertir a string con fmt.Sprint o similar
	var dynamicMap map[string]any
	if err := json.Unmarshal(unquotedJSON, &dynamicMap); err != nil {
		t.Fatalf("error en unmarshal dinamico: %v", err)
	}

	rawNum, ok := dynamicMap["unit_cost"].(float64)
	if !ok {
		t.Fatalf("se esperaba float64 en JSON dinamico")
	}

	// Si alguien convierte float64 con fmt.Sprint a "15.5", ValidateAndParseUnitCost lo parsea bien,
	// pero si el float64 genera notación científica (ej. 1e12 o 1e-5), el dominio lo rechaza terminantemente:
	_, sciErr := domain.ValidateAndParseUnitCost(fmt.Sprintf("%e", rawNum))
	if !errors.Is(sciErr, domain.ErrScientificCost) {
		t.Fatalf("esperaba ErrScientificCost al formatear float en notacion cientifica, obtuvo: %v", sciErr)
	}
}
