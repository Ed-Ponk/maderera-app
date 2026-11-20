package domain

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/google/uuid"
)

type CutPiece struct {
	VariantID       uuid.UUID
	ProductTypeCode string
	Quantity        int
	Attributes      map[string]string
}

// parseRat parses a decimal or fractional string into a *big.Rat
func parseRat(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty number string")
	}
	r := new(big.Rat)
	if _, ok := r.SetString(s); !ok {
		return nil, fmt.Errorf("invalid numeric value: %q", s)
	}
	return r, nil
}

// CalculateTablonPT computes Pie Tablar (PT) as (thickness_in * width_in * length_ft) / 12
func CalculateTablonPT(thicknessInches, widthInches, lengthFeet string) (*big.Rat, error) {
	t, err := parseRat(thicknessInches)
	if err != nil {
		return nil, fmt.Errorf("invalid thickness: %w", err)
	}
	w, err := parseRat(widthInches)
	if err != nil {
		return nil, fmt.Errorf("invalid width: %w", err)
	}
	l, err := parseRat(lengthFeet)
	if err != nil {
		return nil, fmt.Errorf("invalid length: %w", err)
	}

	tw := new(big.Rat).Mul(t, w)
	twl := new(big.Rat).Mul(tw, l)
	twlOver12 := new(big.Rat).Quo(twl, big.NewRat(12, 1))

	return twlOver12, nil
}

// CalculateTriplayAreaM2 computes area in m2 as width_m * length_m
func CalculateTriplayAreaM2(widthMeters, lengthMeters string) (*big.Rat, error) {
	w, err := parseRat(widthMeters)
	if err != nil {
		return nil, fmt.Errorf("invalid width: %w", err)
	}
	l, err := parseRat(lengthFeetOrMeters(lengthMeters))
	if err != nil {
		return nil, fmt.Errorf("invalid length: %w", err)
	}

	area := new(big.Rat).Mul(w, l)
	return area, nil
}

func lengthFeetOrMeters(s string) string {
	return strings.TrimSpace(s)
}

// ValidateCut evaluates exact conservation of volume or area for timber and plywood cuts
func ValidateCut(original CutPiece, pieces []CutPiece) (*big.Rat, bool, error) {
	if original.Quantity != 1 {
		return nil, false, ErrCutMustHaveOneOutput
	}
	if len(pieces) == 0 {
		return nil, false, ErrCutMustHaveAtLeastOneInput
	}

	productType := strings.ToLower(strings.TrimSpace(original.ProductTypeCode))
	for _, p := range pieces {
		if strings.ToLower(strings.TrimSpace(p.ProductTypeCode)) != productType {
			return nil, false, ErrMismatchedProductTypeInCut
		}
		if p.Quantity <= 0 {
			return nil, false, ErrPositiveDeltaRequired
		}
	}

	switch productType {
	case "tablon":
		origPT, err := CalculateTablonPT(
			original.Attributes["espesor"],
			original.Attributes["ancho"],
			original.Attributes["largo"],
		)
		if err != nil {
			return nil, false, fmt.Errorf("original tablon dimensions invalid: %w", err)
		}

		totalPiecesPT := new(big.Rat)
		for _, p := range pieces {
			piecePT, err := CalculateTablonPT(
				p.Attributes["espesor"],
				p.Attributes["ancho"],
				p.Attributes["largo"],
			)
			if err != nil {
				return nil, false, fmt.Errorf("piece tablon dimensions invalid: %w", err)
			}
			qtyRat := big.NewRat(int64(p.Quantity), 1)
			subTotal := new(big.Rat).Mul(piecePT, qtyRat)
			totalPiecesPT.Add(totalPiecesPT, subTotal)
		}

		cmp := totalPiecesPT.Cmp(origPT)
		if cmp > 0 {
			return nil, false, ErrCutVolumeExceeded
		}
		if cmp < 0 {
			waste := new(big.Rat).Sub(origPT, totalPiecesPT)
			return waste, true, nil
		}
		return new(big.Rat), false, nil

	case "triplay":
		origArea, err := CalculateTriplayAreaM2(
			original.Attributes["ancho"],
			original.Attributes["largo"],
		)
		if err != nil {
			return nil, false, fmt.Errorf("original triplay dimensions invalid: %w", err)
		}

		totalPiecesArea := new(big.Rat)
		for _, p := range pieces {
			pieceArea, err := CalculateTriplayAreaM2(
				p.Attributes["ancho"],
				p.Attributes["largo"],
			)
			if err != nil {
				return nil, false, fmt.Errorf("piece triplay dimensions invalid: %w", err)
			}
			qtyRat := big.NewRat(int64(p.Quantity), 1)
			subTotal := new(big.Rat).Mul(pieceArea, qtyRat)
			totalPiecesArea.Add(totalPiecesArea, subTotal)
		}

		cmp := totalPiecesArea.Cmp(origArea)
		if cmp > 0 {
			return nil, false, ErrCutVolumeExceeded
		}
		if cmp < 0 {
			waste := new(big.Rat).Sub(origArea, totalPiecesArea)
			return waste, true, nil
		}
		return new(big.Rat), false, nil

	default:
		return nil, false, fmt.Errorf("unsupported product type for cut: %s", productType)
	}
}
