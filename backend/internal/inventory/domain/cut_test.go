package domain_test

import (
	"math/big"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"maderera/backend/internal/inventory/domain"
)

func TestCalculateTablonPT(t *testing.T) {
	tests := []struct {
		name       string
		thickness  string
		width      string
		length     string
		expectedPT string
	}{
		{
			name:       "2x6x12 piece",
			thickness:  "2",
			width:      "6",
			length:     "12",
			expectedPT: "12",
		},
		{
			name:       "1.5x4x10 piece",
			thickness:  "1.5",
			width:      "4",
			length:     "10",
			expectedPT: "5",
		},
		{
			name:       "1x8x14 piece",
			thickness:  "1",
			width:      "8",
			length:     "14",
			expectedPT: "28/3", // 9.3333...
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pt, err := domain.CalculateTablonPT(tt.thickness, tt.width, tt.length)
			require.NoError(t, err)

			expected := new(big.Rat)
			_, ok := expected.SetString(tt.expectedPT)
			require.True(t, ok)

			assert.Equal(t, 0, pt.Cmp(expected))
		})
	}
}

func TestCalculateTriplayAreaM2(t *testing.T) {
	tests := []struct {
		name         string
		width        string
		length       string
		expectedArea string
	}{
		{
			name:         "Standard plywood sheet 1.22 x 2.44",
			width:        "1.22",
			length:       "2.44",
			expectedArea: "2.9768",
		},
		{
			name:         "Half sheet 1.22 x 1.22",
			width:        "1.22",
			length:       "1.22",
			expectedArea: "1.4884",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			area, err := domain.CalculateTriplayAreaM2(tt.width, tt.length)
			require.NoError(t, err)

			expected := new(big.Rat)
			_, ok := expected.SetString(tt.expectedArea)
			require.True(t, ok)

			assert.Equal(t, 0, area.Cmp(expected))
		})
	}
}

func TestValidateCut_Tablon(t *testing.T) {
	orig := domain.CutPiece{
		VariantID:       uuid.New(),
		ProductTypeCode: "tablon",
		Quantity:        1,
		Attributes: map[string]string{
			"espesor": "2",
			"ancho":   "6",
			"largo":   "12", // 12 PT
		},
	}

	t.Run("corte exacto sin merma (2 piezas de 2x6x6)", func(t *testing.T) {
		pieces := []domain.CutPiece{
			{
				VariantID:       uuid.New(),
				ProductTypeCode: "tablon",
				Quantity:        2,
				Attributes: map[string]string{
					"espesor": "2",
					"ancho":   "6",
					"largo":   "6", // 6 PT c/u * 2 = 12 PT
				},
			},
		}

		waste, hasWaste, err := domain.ValidateCut(orig, pieces)
		require.NoError(t, err)
		assert.False(t, hasWaste)
		assert.Equal(t, 0, waste.Cmp(new(big.Rat)))
	})

	t.Run("corte con merma fisica (1 pieza de 2x6x10 genera 2 PT de merma)", func(t *testing.T) {
		pieces := []domain.CutPiece{
			{
				VariantID:       uuid.New(),
				ProductTypeCode: "tablon",
				Quantity:        1,
				Attributes: map[string]string{
					"espesor": "2",
					"ancho":   "6",
					"largo":   "10", // 10 PT
				},
			},
		}

		waste, hasWaste, err := domain.ValidateCut(orig, pieces)
		require.NoError(t, err)
		assert.True(t, hasWaste)
		assert.Equal(t, 0, waste.Cmp(big.NewRat(2, 1)))
	})

	t.Run("rechazo con ErrCutVolumeExceeded si piezas superan la original (2 piezas de 2x6x8 = 16 PT > 12 PT)", func(t *testing.T) {
		pieces := []domain.CutPiece{
			{
				VariantID:       uuid.New(),
				ProductTypeCode: "tablon",
				Quantity:        2,
				Attributes: map[string]string{
					"espesor": "2",
					"ancho":   "6",
					"largo":   "8", // 8 PT c/u * 2 = 16 PT
				},
			},
		}

		_, _, err := domain.ValidateCut(orig, pieces)
		assert.ErrorIs(t, err, domain.ErrCutVolumeExceeded)
	})
}

func TestValidateCut_Triplay(t *testing.T) {
	orig := domain.CutPiece{
		VariantID:       uuid.New(),
		ProductTypeCode: "triplay",
		Quantity:        1,
		Attributes: map[string]string{
			"ancho": "1.22",
			"largo": "2.44", // 2.9768 m2
		},
	}

	t.Run("corte exacto sin merma (dos mitades de 1.22 x 1.22)", func(t *testing.T) {
		pieces := []domain.CutPiece{
			{
				VariantID:       uuid.New(),
				ProductTypeCode: "triplay",
				Quantity:        2,
				Attributes: map[string]string{
					"ancho": "1.22",
					"largo": "1.22", // 1.4884 m2 * 2 = 2.9768 m2
				},
			},
		}

		waste, hasWaste, err := domain.ValidateCut(orig, pieces)
		require.NoError(t, err)
		assert.False(t, hasWaste)
		assert.Equal(t, 0, waste.Cmp(new(big.Rat)))
	})

	t.Run("rechazo si área supera original", func(t *testing.T) {
		pieces := []domain.CutPiece{
			{
				VariantID:       uuid.New(),
				ProductTypeCode: "triplay",
				Quantity:        3,
				Attributes: map[string]string{
					"ancho": "1.22",
					"largo": "1.22", // 3 * 1.4884 > 2.9768
				},
			},
		}

		_, _, err := domain.ValidateCut(orig, pieces)
		assert.ErrorIs(t, err, domain.ErrCutVolumeExceeded)
	})
}
