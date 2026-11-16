package usecases

import (
	"context"

	"github.com/google/uuid"

	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/repositories"
	apperrors "maderera/backend/platform/errors"
)

type ListVariantsInput struct {
	ActorRole          string
	ActorWarehouseIDs  []uuid.UUID
	ProductTypeID      string
	ProductID          *uuid.UUID
	ActiveOnly         bool
}

type ListVariantsUseCase struct {
	repo repositories.CatalogRepository
}

func NewListVariantsUseCase(repo repositories.CatalogRepository) *ListVariantsUseCase {
	return &ListVariantsUseCase{repo: repo}
}

func (uc *ListVariantsUseCase) Execute(ctx context.Context, input ListVariantsInput) ([]domain.Variant, error) {
	// Verificar que el rol sea válido
	switch input.ActorRole {
	case "dueño", "administrativo", "ventas", "encargado_almacen":
	default:
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	variants, err := uc.repo.ListVariants(ctx, input.ProductTypeID, input.ProductID, input.ActiveOnly)
	if err != nil {
		return nil, err
	}

	if len(variants) == 0 {
		return []domain.Variant{}, nil
	}

	// Obtener tipos de producto para conocer measure_profile
	types, err := uc.repo.ListProductTypes(ctx)
	if err != nil {
		return nil, err
	}
	typeMap := make(map[string]domain.ProductType)
	for _, t := range types {
		typeMap[t.ID] = t
	}

	// Resolver precios según el rol
	var pricesByVariant map[uuid.UUID][]domain.PriceView
	if input.ActorRole == "encargado_almacen" {
		// Encargado de almacén no ve precios
		pricesByVariant = make(map[uuid.UUID][]domain.PriceView)
	} else if input.ActorRole == "ventas" {
		// Ventas solo ve precios de sus sedes asignadas
		variantIDs := make([]uuid.UUID, len(variants))
		for i, v := range variants {
			variantIDs[i] = v.ID
		}
		pricesByVariant, err = uc.repo.GetPricesByVariantIDs(ctx, variantIDs, input.ActorWarehouseIDs)
		if err != nil {
			return nil, err
		}
	} else {
		// Dueño y Administrativo ven precios de todas las sedes
		variantIDs := make([]uuid.UUID, len(variants))
		for i, v := range variants {
			variantIDs[i] = v.ID
		}
		pricesByVariant, err = uc.repo.GetPricesByVariantIDs(ctx, variantIDs, nil)
		if err != nil {
			return nil, err
		}
	}

	// Enriquecer variantes con precios y volumen nominal derivado
	for i := range variants {
		v := &variants[i]
		if pv, exists := pricesByVariant[v.ID]; exists {
			v.Prices = pv
		} else {
			v.Prices = []domain.PriceView{}
		}

		ptInfo, ok := typeMap[v.ProductTypeID]
		if ok && ptInfo.MeasureProfile == domain.MeasureProfileBoardFoot {
			// Calcular volumen nominal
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
	}

	return variants, nil
}
