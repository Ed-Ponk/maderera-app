package usecases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/repositories"
	apperrors "maderera/backend/platform/errors"
)

type CreateVariantInput struct {
	ProductID  uuid.UUID
	SKU        string
	Attributes map[string]any
	ActorID    uuid.UUID
	ActorRole  string
	IPAddress  string
	UserAgent  string
}

type CreateVariantUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewCreateVariantUseCase(repo repositories.CatalogRepository, auditRepo auditRepos.AuditRepository) *CreateVariantUseCase {
	return &CreateVariantUseCase{
		repo:      repo,
		auditRepo: auditRepo,
	}
}

func (uc *CreateVariantUseCase) Execute(ctx context.Context, input CreateVariantInput) (*domain.Variant, error) {
	// 1. Permisos: Dueño y Administrativo
	if input.ActorRole != "dueño" && input.ActorRole != "administrativo" {
		return nil, apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Validar que el producto existe y está activo
	product, err := uc.repo.GetProductByID(ctx, input.ProductID)
	if err != nil {
		return nil, err
	}
	if !product.IsActive {
		return nil, apperrors.NewWithMessage(apperrors.CodeConflict, "no se pueden agregar variantes a un producto inactivo")
	}

	// 3. Obtener definiciones de atributos para el tipo de producto
	defs, err := uc.repo.ListAttributeDefinitions(ctx, product.ProductTypeID)
	if err != nil {
		return nil, err
	}

	// 4. Validar atributos y construir clave canónica
	canonicalKey, normalizedAttrs, err := domain.BuildCanonicalKey(input.Attributes, defs)
	if err != nil {
		return nil, err
	}

	// 5. SKU autogenerado si no fue provisto
	sku := strings.TrimSpace(input.SKU)
	if sku == "" {
		hash := sha256.Sum256([]byte(canonicalKey))
		sku = fmt.Sprintf("%s-%s", product.Code, strings.ToUpper(hex.EncodeToString(hash[:4])))
	}

	variant := &domain.Variant{
		ID:            uuid.New(),
		ProductID:     product.ID,
		ProductTypeID: product.ProductTypeID,
		SKU:           sku,
		Attributes:    normalizedAttrs,
		CanonicalKey:  canonicalKey,
		IsActive:      true,
		Prices:        []domain.PriceView{},
	}

	if err := uc.repo.CreateVariant(ctx, variant); err != nil {
		return nil, err
	}

	// 6. Auditoría inmutable (old_data nil en creación)
	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "variant.created",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.IPAddress,
		UserAgent:  input.UserAgent,
		EntityType: "variant",
		EntityID:   variant.ID.String(),
		OldData:    nil,
		NewData: map[string]any{
			"id":              variant.ID.String(),
			"product_id":      variant.ProductID.String(),
			"product_type_id": variant.ProductTypeID,
			"sku":             variant.SKU,
			"canonical_key":   variant.CanonicalKey,
			"attributes":      variant.Attributes,
		},
	})

	return variant, nil
}
