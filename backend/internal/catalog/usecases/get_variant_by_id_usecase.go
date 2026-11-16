package usecases

import (
	"context"

	"github.com/google/uuid"

	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/repositories"
	apperrors "maderera/backend/platform/errors"
)

type GetVariantByIDInput struct {
	VariantID         uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
}

type GetVariantByIDUseCase struct {
	repo repositories.CatalogRepository
}

func NewGetVariantByIDUseCase(repo repositories.CatalogRepository) *GetVariantByIDUseCase {
	return &GetVariantByIDUseCase{repo: repo}
}

func (uc *GetVariantByIDUseCase) Execute(ctx context.Context, input GetVariantByIDInput) (*domain.Variant, error) {
	switch input.ActorRole {
	case "dueño", "administrativo", "ventas", "encargado_almacen":
	default:
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	v, err := uc.repo.GetVariantByID(ctx, input.VariantID)
	if err != nil {
		return nil, err
	}

	ptInfo, err := uc.repo.GetProductTypeByID(ctx, v.ProductTypeID)
	if err != nil {
		return nil, err
	}

	// Precios según rol
	if input.ActorRole == "encargado_almacen" {
		v.Prices = []domain.PriceView{}
	} else if input.ActorRole == "ventas" {
		pricesMap, err := uc.repo.GetPricesByVariantIDs(ctx, []uuid.UUID{v.ID}, input.ActorWarehouseIDs)
		if err != nil {
			return nil, err
		}
		v.Prices = pricesMap[v.ID]
		if v.Prices == nil {
			v.Prices = []domain.PriceView{}
		}
	} else {
		pricesMap, err := uc.repo.GetPricesByVariantIDs(ctx, []uuid.UUID{v.ID}, nil)
		if err != nil {
			return nil, err
		}
		v.Prices = pricesMap[v.ID]
		if v.Prices == nil {
			v.Prices = []domain.PriceView{}
		}
	}

	// Volumen nominal si aplica
	if ptInfo.MeasureProfile == domain.MeasureProfileBoardFoot {
		thStr, hasTh := v.Attributes["espesor"]
		wStr, hasW := v.Attributes["ancho"]
		lStr, hasL := v.Attributes["largo"]
		if hasTh && hasW && hasL {
			thRat, err1 := domain.ParseRat(thStr.(string))
			wRat, err2 := domain.ParseRat(wStr.(string))
			lRat, err3 := domain.ParseRat(lStr.(string))
			if err1 == nil && err2 == nil && err3 == nil {
				if bf, errBf := domain.CalculateBoardFeet(thRat, wRat, lRat); errBf == nil {
					if m3, errM3 := domain.BoardFeetToCubicMeters(bf); errM3 == nil {
						v.NominalVolume = &domain.NominalVolume{
							BoardFeet:   domain.FormatBoardFeet(bf),
							CubicMeters: domain.FormatCubicMeters(m3),
						}
					}
				}
			}
		}
	}

	return v, nil
}
