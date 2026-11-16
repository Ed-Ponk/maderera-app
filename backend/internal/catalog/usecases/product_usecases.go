package usecases

import (
	"context"
	"strings"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/repositories"
	apperrors "maderera/backend/platform/errors"
)

type ListProductsUseCase struct {
	repo repositories.CatalogRepository
}

func NewListProductsUseCase(repo repositories.CatalogRepository) *ListProductsUseCase {
	return &ListProductsUseCase{repo: repo}
}

func (uc *ListProductsUseCase) Execute(ctx context.Context, productTypeID string) ([]domain.Product, error) {
	return uc.repo.ListProducts(ctx, productTypeID)
}

type CreateProductInput struct {
	ProductTypeID string
	Code          string
	Name          string
	Description   string
	ActorID       uuid.UUID
	ActorRole     string
	IPAddress     string
	UserAgent     string
}

type CreateProductUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewCreateProductUseCase(repo repositories.CatalogRepository, auditRepo auditRepos.AuditRepository) *CreateProductUseCase {
	return &CreateProductUseCase{repo: repo, auditRepo: auditRepo}
}

func (uc *CreateProductUseCase) Execute(ctx context.Context, input CreateProductInput) (*domain.Product, error) {
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	code := strings.TrimSpace(strings.ToUpper(input.Code))
	name := strings.TrimSpace(input.Name)
	if code == "" || name == "" {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "código y nombre de producto son obligatorios")
	}

	// Validar que el tipo de producto exista y esté activo
	pt, err := uc.repo.GetProductTypeByID(ctx, input.ProductTypeID)
	if err != nil {
		return nil, err
	}
	if !pt.IsActive {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "no se pueden crear productos bajo un tipo de producto inactivo")
	}

	product := &domain.Product{
		ID:            uuid.New(),
		ProductTypeID: input.ProductTypeID,
		Code:          code,
		Name:          name,
		Description:   strings.TrimSpace(input.Description),
		IsActive:      true,
	}

	if err := uc.repo.CreateProduct(ctx, product); err != nil {
		return nil, err
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "product.created",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.IPAddress,
		UserAgent:  input.UserAgent,
		EntityType: "product",
		EntityID:   product.ID.String(),
		OldData:    nil,
		NewData: map[string]any{
			"id":              product.ID.String(),
			"code":            product.Code,
			"name":            product.Name,
			"product_type_id": product.ProductTypeID,
		},
	})

	return product, nil
}

type UpdateProductInput struct {
	ProductID   uuid.UUID
	Name        string
	Description string
	ActorID     uuid.UUID
	ActorRole   string
	IPAddress   string
	UserAgent   string
}

type UpdateProductUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewUpdateProductUseCase(repo repositories.CatalogRepository, auditRepo auditRepos.AuditRepository) *UpdateProductUseCase {
	return &UpdateProductUseCase{repo: repo, auditRepo: auditRepo}
}

func (uc *UpdateProductUseCase) Execute(ctx context.Context, input UpdateProductInput) (*domain.Product, error) {
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	prod, err := uc.repo.GetProductByID(ctx, input.ProductID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = prod.Name
	}
	desc := strings.TrimSpace(input.Description)

	oldName := prod.Name
	oldDesc := prod.Description

	if err := uc.repo.UpdateProduct(ctx, prod.ID, name, desc); err != nil {
		return nil, err
	}

	prod.Name = name
	prod.Description = desc

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "product.updated",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.IPAddress,
		UserAgent:  input.UserAgent,
		EntityType: "product",
		EntityID:   prod.ID.String(),
		OldData: map[string]any{
			"name":        oldName,
			"description": oldDesc,
		},
		NewData: map[string]any{
			"name":        name,
			"description": desc,
		},
	})

	return prod, nil
}

type DeactivateProductUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewDeactivateProductUseCase(repo repositories.CatalogRepository, auditRepo auditRepos.AuditRepository) *DeactivateProductUseCase {
	return &DeactivateProductUseCase{repo: repo, auditRepo: auditRepo}
}

func (uc *DeactivateProductUseCase) Execute(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, actorRole, ip, ua string) error {
	if actorRole != "dueño" && actorRole != "administrativo" {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	prod, err := uc.repo.GetProductByID(ctx, productID)
	if err != nil {
		return err
	}

	if !prod.IsActive {
		return nil
	}

	// Regla: No desactivar si tiene variantes activas
	activeVariantsCount, err := uc.repo.CountActiveVariantsByProduct(ctx, productID)
	if err != nil {
		return err
	}
	if activeVariantsCount > 0 {
		return apperrors.New(apperrors.CodeCannotDeactivateWithActiveVariants)
	}

	if err := uc.repo.DeactivateProduct(ctx, productID); err != nil {
		return err
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "product.deactivated",
		ActorID:    &actorID,
		ActorRole:  actorRole,
		IPAddress:  ip,
		UserAgent:  ua,
		EntityType: "product",
		EntityID:   productID.String(),
		OldData:    map[string]any{"is_active": true},
		NewData:    map[string]any{"is_active": false},
	})

	return nil
}

type ActivateProductUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewActivateProductUseCase(repo repositories.CatalogRepository, auditRepo auditRepos.AuditRepository) *ActivateProductUseCase {
	return &ActivateProductUseCase{repo: repo, auditRepo: auditRepo}
}

func (uc *ActivateProductUseCase) Execute(ctx context.Context, productID uuid.UUID, actorID uuid.UUID, actorRole, ip, ua string) error {
	if actorRole != "dueño" && actorRole != "administrativo" {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	prod, err := uc.repo.GetProductByID(ctx, productID)
	if err != nil {
		return err
	}

	if prod.IsActive {
		return nil
	}

	if err := uc.repo.ActivateProduct(ctx, productID); err != nil {
		return err
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "product.activated",
		ActorID:    &actorID,
		ActorRole:  actorRole,
		IPAddress:  ip,
		UserAgent:  ua,
		EntityType: "product",
		EntityID:   productID.String(),
		OldData:    map[string]any{"is_active": false},
		NewData:    map[string]any{"is_active": true},
	})

	return nil
}

type DeactivateProductTypeUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewDeactivateProductTypeUseCase(repo repositories.CatalogRepository, auditRepo auditRepos.AuditRepository) *DeactivateProductTypeUseCase {
	return &DeactivateProductTypeUseCase{repo: repo, auditRepo: auditRepo}
}

func (uc *DeactivateProductTypeUseCase) Execute(ctx context.Context, typeID string, actorID uuid.UUID, actorRole, ip, ua string) error {
	if actorRole != "dueño" {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	pt, err := uc.repo.GetProductTypeByID(ctx, typeID)
	if err != nil {
		return err
	}

	if !pt.IsActive {
		return nil
	}

	// Regla: No desactivar si tiene productos activos asociados
	activeProdsCount, err := uc.repo.CountActiveProductsByType(ctx, typeID)
	if err != nil {
		return err
	}
	if activeProdsCount > 0 {
		return apperrors.New(apperrors.CodeCannotDeactivateWithActiveProducts)
	}

	if err := uc.repo.DeactivateProductType(ctx, typeID); err != nil {
		return err
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "product_type.deactivated",
		ActorID:    &actorID,
		ActorRole:  actorRole,
		IPAddress:  ip,
		UserAgent:  ua,
		EntityType: "product_type",
		EntityID:   typeID,
		OldData:    map[string]any{"is_active": true},
		NewData:    map[string]any{"is_active": false},
	})

	return nil
}
