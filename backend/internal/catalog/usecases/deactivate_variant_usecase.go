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

type DeactivateVariantInput struct {
	VariantID uuid.UUID
	ActorID   uuid.UUID
	ActorRole string
	IPAddress string
	UserAgent string
}

type DeactivateVariantUseCase struct {
	repo            repositories.CatalogRepository
	movementChecker domain.MovementChecker
	auditRepo       auditRepos.AuditRepository
}

func NewDeactivateVariantUseCase(
	repo repositories.CatalogRepository,
	movementChecker domain.MovementChecker,
	auditRepo auditRepos.AuditRepository,
) *DeactivateVariantUseCase {
	return &DeactivateVariantUseCase{
		repo:            repo,
		movementChecker: movementChecker,
		auditRepo:       auditRepo,
	}
}

func (uc *DeactivateVariantUseCase) Execute(ctx context.Context, input DeactivateVariantInput) error {
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	variant, err := uc.repo.GetVariantByID(ctx, input.VariantID)
	if err != nil {
		return err
	}

	if !variant.IsActive {
		return nil
	}

	hasMovements, err := uc.movementChecker.HasMovements(ctx, variant.ID)
	if err != nil {
		return err
	}
	if hasMovements {
		return apperrors.NewWithMessage(apperrors.CodeConflict, "no se puede desactivar una variante con movimientos históricos registrados")
	}

	if err := uc.repo.DeactivateVariant(ctx, variant.ID); err != nil {
		return err
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "variant.deactivated",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.IPAddress,
		UserAgent:  input.UserAgent,
		EntityType: "variant",
		EntityID:   variant.ID.String(),
		OldData:    map[string]any{"is_active": true},
		NewData:    map[string]any{"is_active": false},
	})

	return nil
}

type ActivateVariantInput struct {
	VariantID uuid.UUID
	ActorID   uuid.UUID
	ActorRole string
	IPAddress string
	UserAgent string
}

type ActivateVariantUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewActivateVariantUseCase(repo repositories.CatalogRepository, auditRepo auditRepos.AuditRepository) *ActivateVariantUseCase {
	return &ActivateVariantUseCase{
		repo:      repo,
		auditRepo: auditRepo,
	}
}

func (uc *ActivateVariantUseCase) Execute(ctx context.Context, input ActivateVariantInput) error {
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	variant, err := uc.repo.GetVariantByID(ctx, input.VariantID)
	if err != nil {
		return err
	}

	if variant.IsActive {
		return nil
	}

	if err := uc.repo.ActivateVariant(ctx, variant.ID); err != nil {
		return err
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "variant.activated",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.IPAddress,
		UserAgent:  input.UserAgent,
		EntityType: "variant",
		EntityID:   variant.ID.String(),
		OldData:    map[string]any{"is_active": false},
		NewData:    map[string]any{"is_active": true},
	})

	return nil
}
