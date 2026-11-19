package domain_test

import (
	"testing"

	"maderera/backend/internal/catalog/domain"
)

func TestMeasurement_CalculateBoardFeet_Precision(t *testing.T) {
	// 2" x 8" x 10' => (2 * 8 * 10) / 12 = 160 / 12 = 40 / 3 = 13.3333... pt
	th, _ := domain.ParseRat("2")
	w, _ := domain.ParseRat("8")
	l, _ := domain.ParseRat("10")

	pt, err := domain.CalculateBoardFeet(th, w, l)
	if err != nil {
		t.Fatalf("error inesperado calculando pie tablar: %v", err)
	}

	formattedPt := domain.FormatBoardFeet(pt)
	if formattedPt != "13.33" {
		t.Errorf("esperado 13.33 pt, obtenido: %s", formattedPt)
	}

	// Conversión a metros cúbicos: (40/3) / 423.776 = 40000 / 1271328 = 0.031463... m³ => 0.0315
	m3, err := domain.BoardFeetToCubicMeters(pt)
	if err != nil {
		t.Fatalf("error convirtiendo pt a m3: %v", err)
	}

	formattedM3 := domain.FormatCubicMeters(m3)
	if formattedM3 != "0.0315" {
		t.Errorf("esperado 0.0315 m3, obtenido: %s", formattedM3)
	}
}

func TestMeasurement_BidirectionalConversion_Exactness(t *testing.T) {
	// 1 m3 debe ser exactamente 423.776 pt
	oneM3, _ := domain.ParseRat("1")
	pt, err := domain.CubicMetersToBoardFeet(oneM3)
	if err != nil {
		t.Fatalf("error convirtiendo m3 a pt: %v", err)
	}

	factorRat, _ := domain.ParseRat(domain.BoardFootToCubicMeterFactor)
	if pt.Cmp(factorRat) != 0 {
		t.Errorf("esperado %s pt para 1 m3, obtenido %s", factorRat.String(), pt.String())
	}

	// De vuelta a m3
	backM3, err := domain.BoardFeetToCubicMeters(pt)
	if err != nil {
		t.Fatalf("error convirtiendo pt a m3: %v", err)
	}

	if backM3.Cmp(oneM3) != 0 {
		t.Errorf("esperado 1 m3 tras ida y vuelta, obtenido %s", backM3.String())
	}
}

func TestMeasurement_PricingEquivalence_WithoutPerM3Price(t *testing.T) {
	// Validar que calcular importe desde m³ o desde pt da exactamente el mismo resultado
	pricePerPt, _ := domain.ParseRat("8.50")
	m3Val, _ := domain.ParseRat("2.5")

	totalFromM3, err := domain.CalculateTotalFromCubicMeters(m3Val, pricePerPt)
	if err != nil {
		t.Fatalf("error calculando total desde m3: %v", err)
	}

	ptVal, err := domain.CubicMetersToBoardFeet(m3Val)
	if err != nil {
		t.Fatalf("error calculando pt: %v", err)
	}

	totalFromPt, err := domain.CalculateTotalFromBoardFeet(ptVal, pricePerPt)
	if err != nil {
		t.Fatalf("error calculando total desde pt: %v", err)
	}

	if totalFromM3.Cmp(totalFromPt) != 0 {
		t.Errorf("inconsistencia en totales: m3=%s, pt=%s", totalFromM3.String(), totalFromPt.String())
	}
}

func TestMeasurement_RejectsInvalidInput(t *testing.T) {
	zero, _ := domain.ParseRat("0")
	neg, _ := domain.ParseRat("-1")
	pos, _ := domain.ParseRat("1")

	if _, err := domain.CalculateBoardFeet(zero, pos, pos); err == nil {
		t.Error("debe rechazar dimensión 0")
	}
	if _, err := domain.CalculateBoardFeet(pos, neg, pos); err == nil {
		t.Error("debe rechazar dimensión negativa")
	}
	if _, err := domain.CalculateBoardFeet(nil, pos, pos); err == nil {
		t.Error("debe rechazar puntero nil")
	}
}

func TestMeasurement_ConvertUnit_ExactRational(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		fromUnit string
		toUnit   string
		expected string
	}{
		{"50.8 mm to in", "50.8", "mm", "in", "2"},
		{"25.4 mm to in", "25.4", "mm", "in", "1"},
		{"12 in to ft", "12", "in", "ft", "1"},
		{"2 ft to in", "2", "ft", "in", "24"},
		{"1000 mm to m", "1000", "mm", "m", "1"},
		{"1 m to cm", "1", "m", "cm", "100"},
		{"100 cm to m", "100", "cm", "m", "1"},
		{"identical units mm to mm", "42.5", "mm", "mm", "42.5"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := domain.ParseRat(tc.input)
			if err != nil {
				t.Fatalf("ParseRat error: %v", err)
			}
			res, err := domain.ConvertUnit(r, tc.fromUnit, tc.toUnit)
			if err != nil {
				t.Fatalf("ConvertUnit error: %v", err)
			}
			resStr := domain.FormatCanonicalNumber(res)
			if resStr != tc.expected {
				t.Errorf("de %s %s a %s: esperado %s, obtenido %s", tc.input, tc.fromUnit, tc.toUnit, tc.expected, resStr)
			}
		})
	}

	// Casos de error
	r, _ := domain.ParseRat("10")
	if _, err := domain.ConvertUnit(r, "km", "m"); err == nil {
		t.Error("debe rechazar unidad fromUnit no soportada 'km'")
	}
	if _, err := domain.ConvertUnit(r, "m", "yarda"); err == nil {
		t.Error("debe rechazar unidad toUnit no soportada 'yarda'")
	}
	if _, err := domain.ConvertUnit(nil, "m", "cm"); err == nil {
		t.Error("debe rechazar valor nil")
	}
}
