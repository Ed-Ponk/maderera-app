package domain_test

import (
	"testing"

	"maderera/backend/internal/identity/domain"
)

func TestValidateWarehouseCode(t *testing.T) {
	tests := []struct {
		code  string
		valid bool
	}{
		{"PAITA", true},
		{"CHICLAYO", true},
		{"TALARA", true},
		{"PIURA_NORTE_1", true},
		{"SEDE_2026", true},
		{"AB", false},              // < 3 chars
		{"paita", false},           // lowercase
		{"PAITA NORTE", false},     // contains space
		{"PAITA-NORTE", false},     // contains hyphen (only underscore allowed)
		{"CODIGO_DEMASIADO_LARGO_MAS_DE_VEINTE", false}, // > 20 chars
		{"", false},                // empty
	}

	for _, tc := range tests {
		err := domain.ValidateWarehouseCode(tc.code)
		if tc.valid && err != nil {
			t.Errorf("esperaba código '%s' válido, pero falló: %v", tc.code, err)
		}
		if !tc.valid && err == nil {
			t.Errorf("esperaba código '%s' inválido, pero pasó", tc.code)
		}
	}
}
