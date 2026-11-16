package usecases

import (
	"context"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/repositories"
	apperrors "maderera/backend/platform/errors"
)

type UpdateVariantInput struct {
	VariantID  uuid.UUID
	Attributes map[string]any
	ActorID    uuid.UUID
	ActorRole  string
	IPAddress  string
	UserAgent  string
}

type UpdateVariantUseCase struct {
	repo            repositories.CatalogRepository
	movementChecker domain.MovementChecker
	auditRepo       auditRepos.AuditRepository
}

func NewUpdateVariantUseCase(
	repo repositories.CatalogRepository,
	movementChecker domain.MovementChecker,
	auditRepo auditRepos.AuditRepository,
) *UpdateVariantUseCase {
	return &UpdateVariantUseCase{
		repo:            repo,
		movementChecker: movementChecker,
		auditRepo:       auditRepo,
	}
}

func (uc *UpdateVariantUseCase) Execute(ctx context.Context, input UpdateVariantInput) (*domain.Variant, error) {
	// 1. Permisos: Dueño y Administrativo
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Obtener variante existente
	variant, err := uc.repo.GetVariantByID(ctx, input.VariantID)
	if err != nil {
		return nil, err
	}

	// 3. Regla de negocio crítica: Bloquear edición si existen movimientos en kardex
	hasMovements, err := uc.movementChecker.HasMovements(ctx, variant.ID)
	if err != nil {
		return nil, err
	}
	if hasMovements {
		return nil, apperrors.New(apperrors.CodeVariantHasMovements)
	}

	// 4. Validar nuevos atributos
	defs, err := uc.repo.ListAttributeDefinitions(ctx, variant.ProductTypeID)
	if err != nil {
		return nil, err
	}

	canonicalKey, normalizedAttrs, err := domain.BuildCanonicalKey(input.Attributes, defs)
	if err != nil {
		return nil, err
	}

	oldAttrs := variant.Attributes
	oldKey := variant.CanonicalKey

	// 5. Actualizar en base de datos
	if err := uc.repo.UpdateVariantAttributes(ctx, variant.ID, normalizedAttrs, canonicalKey); err != nil {
		return nil, err
	}

	variant.Attributes = normalizedAttrs
	variant.CanonicalKey = canonicalKey

	// 6. Auditoría inmutable
	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "variant.updated",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.IPAddress,
		UserAgent:  input.UserAgent,
		EntityType: "variant",
		EntityID:   variant.ID.String(),
		OldData: map[string]any{
			"attributes":    oldAttrs,
			"canonical_key": oldKey,
		},
		NewData: map[string]any{
			"attributes":    normalizedAttrs,
			"canonical_key": canonicalKey,
		},
	})

	return variant, nil
}
