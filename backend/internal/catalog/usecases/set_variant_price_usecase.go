package usecases

import (
	"context"
	"math/big"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/repositories"
	apperrors "maderera/backend/platform/errors"
)

type SetVariantPriceInput struct {
	VariantID         uuid.UUID
	WarehouseID       uuid.UUID
	Price             string
	ActorID           uuid.UUID
	ActorRole         string
	ActorWarehouseIDs []uuid.UUID
	IPAddress         string
	UserAgent         string
}

type SetVariantPriceUseCase struct {
	repo repositories.CatalogRepository
}

func NewSetVariantPriceUseCase(repo repositories.CatalogRepository) *SetVariantPriceUseCase {
	return &SetVariantPriceUseCase{repo: repo}
}

func (uc *SetVariantPriceUseCase) Execute(ctx context.Context, input SetVariantPriceInput) error {
	// 1. Verificar permisos ANTES de cualquier transacción (solo Dueño y Administrativo)
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Verificar alcance por sede ANTES de Begin
	if input.ActorRole != "dueño" {
		inScope := false
		for _, wID := range input.ActorWarehouseIDs {
			if wID == input.WarehouseID {
				inScope = true
				break
			}
		}
		if !inScope {
			return apperrors.New(apperrors.CodeWarehouseOutOfScope)
		}
	}

	// 3. Validar que la sede exista y esté activa ANTES de Begin
	warehouseActive, err := uc.repo.IsWarehouseActive(ctx, input.WarehouseID)
	if err != nil {
		return err
	}
	if !warehouseActive {
		return apperrors.NewWithMessage(apperrors.CodeConflict, "la sede no existe o se encuentra inactiva")
	}

	// 4. Validar que la variante exista y esté activa ANTES de Begin
	variant, err := uc.repo.GetVariantByID(ctx, input.VariantID)
	if err != nil {
		return err
	}
	if !variant.IsActive {
		return apperrors.NewWithMessage(apperrors.CodeConflict, "no se pueden actualizar precios de una variante inactiva")
	}

	// 5. Validar formato y positividad del precio
	priceRat, err := domain.ParseRat(input.Price)
	if err != nil {
		return err
	}
	zero := new(big.Rat)
	if priceRat.Cmp(zero) <= 0 {
		return apperrors.NewWithMessage(apperrors.CodeInvalidInput, "el precio debe ser mayor a cero")
	}

	// 6. Preparar estructura de auditoría para ser ejecutada dentro de la misma transacción atómica
	auditEntry := &auditDomain.AuditEntry{
		Action:      "variant_price.updated",
		ActorID:     &input.ActorID,
		ActorRole:   input.ActorRole,
		IPAddress:   input.IPAddress,
		UserAgent:   input.UserAgent,
		EntityType:  "variant_price",
		EntityID:    input.VariantID.String(),
		WarehouseID: &input.WarehouseID,
	}

	// 7. Ejecutar transacción atómica con reloj PostgreSQL y bloqueo FOR UPDATE
	return uc.repo.SetVariantPriceAtomic(ctx, input.VariantID, input.WarehouseID, priceRat, &input.ActorID, auditEntry)
}
