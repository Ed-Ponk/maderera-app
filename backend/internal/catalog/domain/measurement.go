package domain

import (
	"fmt"
	"math/big"
	"strings"

	apperrors "maderera/backend/platform/errors"
)

// BoardFootToCubicMeterFactor es la constante canónica de conversión entre pie tablar y m³.
// 1 m³ = 423.776 pies tablares.
const BoardFootToCubicMeterFactor = "423.776"

// ParseRat convierte un string o número a *big.Rat de manera exacta.
func ParseRat(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "valor numérico vacío")
	}
	r := new(big.Rat)
	if _, ok := r.SetString(s); !ok {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, fmt.Sprintf("valor numérico inválido: %s", s))
	}
	return r, nil
}

// CalculateBoardFeet calcula el volumen en pies tablares (pt) para una pieza de madera aserrada:
// pt = (espesor en pulgadas * ancho en pulgadas * largo en pies) / 12.
func CalculateBoardFeet(thicknessInches, widthInches, lengthFeet *big.Rat) (*big.Rat, error) {
	if thicknessInches == nil || widthInches == nil || lengthFeet == nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "las dimensiones no pueden ser nulas")
	}
	zero := new(big.Rat)
	if thicknessInches.Cmp(zero) <= 0 || widthInches.Cmp(zero) <= 0 || lengthFeet.Cmp(zero) <= 0 {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "las dimensiones deben ser mayores a cero")
	}

	tw := new(big.Rat).Mul(thicknessInches, widthInches)
	twl := new(big.Rat).Mul(tw, lengthFeet)
	twlOver12 := new(big.Rat).Quo(twl, big.NewRat(12, 1))

	return twlOver12, nil
}

// BoardFeetToCubicMeters convierte pies tablares a metros cúbicos de forma exacta:
// m³ = pt / 423.776.
func BoardFeetToCubicMeters(boardFeet *big.Rat) (*big.Rat, error) {
	if boardFeet == nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el valor de pies tablares no puede ser nulo")
	}
	factor, err := ParseRat(BoardFootToCubicMeterFactor)
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Quo(boardFeet, factor), nil
}

// CubicMetersToBoardFeet convierte metros cúbicos a pies tablares de forma exacta:
// pt = m³ * 423.776.
func CubicMetersToBoardFeet(cubicMeters *big.Rat) (*big.Rat, error) {
	if cubicMeters == nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el valor de metros cúbicos no puede ser nulo")
	}
	factor, err := ParseRat(BoardFootToCubicMeterFactor)
	if err != nil {
		return nil, err
	}
	return new(big.Rat).Mul(cubicMeters, factor), nil
}

// CalculateTotalFromBoardFeet calcula el importe monetario multiplicando pt * precio_por_pt.
func CalculateTotalFromBoardFeet(boardFeet, pricePerBoardFoot *big.Rat) (*big.Rat, error) {
	if boardFeet == nil || pricePerBoardFoot == nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "valores nulos en cálculo de importe")
	}
	return new(big.Rat).Mul(boardFeet, pricePerBoardFoot), nil
}

// CalculateTotalFromCubicMeters calcula el importe monetario a partir de m³ convirtiendo a pt internamente:
// total = (m³ * 423.776) * precio_por_pt.
func CalculateTotalFromCubicMeters(cubicMeters, pricePerBoardFoot *big.Rat) (*big.Rat, error) {
	bf, err := CubicMetersToBoardFeet(cubicMeters)
	if err != nil {
		return nil, err
	}
	return CalculateTotalFromBoardFeet(bf, pricePerBoardFoot)
}

// FormatRatToDecimals redondea un *big.Rat a un string con N decimales exactos (half-up).
func FormatRatToDecimals(r *big.Rat, decimals int) string {
	if r == nil {
		return ""
	}
	// Multiplicar por 10^decimals, sumar 1/2 para half-up, y truncar
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	scaledRat := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))

	// Para half-up en números positivos: parte entera de (scaledRat + 1/2)
	half := big.NewRat(1, 2)
	toRound := new(big.Rat).Add(scaledRat, half)
	num := toRound.Num()
	denom := toRound.Denom()
	intVal := new(big.Int).Quo(num, denom)

	s := intVal.String()
	if decimals == 0 {
		return s
	}

	if len(s) <= decimals {
		padded := strings.Repeat("0", decimals-len(s)+1) + s
		s = padded
	}

	intPart := s[:len(s)-decimals]
	decPart := s[len(s)-decimals:]
	return fmt.Sprintf("%s.%s", intPart, decPart)
}

// FormatBoardFeet devuelve la representación comercial estándar con 2 decimales.
func FormatBoardFeet(r *big.Rat) string {
	return FormatRatToDecimals(r, 2)
}

// FormatCubicMeters devuelve la representación de cubicación estándar con 4 decimales.
func FormatCubicMeters(r *big.Rat) string {
	return FormatRatToDecimals(r, 4)
}

func factorToMM(u string) (*big.Rat, error) {
	switch strings.TrimSpace(strings.ToLower(u)) {
	case "mm":
		return big.NewRat(1, 1), nil
	case "cm":
		return big.NewRat(10, 1), nil
	case "m":
		return big.NewRat(1000, 1), nil
	case "in":
		return big.NewRat(127, 5), nil // 25.4 mm = 127/5
	case "ft":
		return big.NewRat(1524, 5), nil // 304.8 mm = 1524/5
	default:
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, fmt.Sprintf("unidad no soportada: %s", u))
	}
}

// ConvertUnit convierte un valor de fromUnit a toUnit usando aritmética racional exacta (*big.Rat).
func ConvertUnit(val *big.Rat, fromUnit, toUnit string) (*big.Rat, error) {
	if val == nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "valor numérico nulo")
	}
	fromUnit = strings.TrimSpace(strings.ToLower(fromUnit))
	toUnit = strings.TrimSpace(strings.ToLower(toUnit))
	if fromUnit == toUnit {
		return new(big.Rat).Set(val), nil
	}

	fromFactor, err := factorToMM(fromUnit)
	if err != nil {
		return nil, err
	}
	toFactor, err := factorToMM(toUnit)
	if err != nil {
		return nil, err
	}

	valMM := new(big.Rat).Mul(val, fromFactor)
	result := new(big.Rat).Quo(valMM, toFactor)
	return result, nil
}

