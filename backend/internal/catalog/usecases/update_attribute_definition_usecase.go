package usecases

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/repositories"
	apperrors "maderera/backend/platform/errors"
)

type UpdateAttributeDefinitionInput struct {
	ProductTypeID string
	AttributeCode string
	Name          string
	Options       []string
	IsRequired    bool
	DisplayOrder  int
	ActorID       uuid.UUID
	ActorRole     string
	IPAddress     string
	UserAgent     string
}

type UpdateAttributeDefinitionUseCase struct {
	repo      repositories.CatalogRepository
	auditRepo auditRepos.AuditRepository
}

func NewUpdateAttributeDefinitionUseCase(
	repo repositories.CatalogRepository,
	auditRepo auditRepos.AuditRepository,
) *UpdateAttributeDefinitionUseCase {
	return &UpdateAttributeDefinitionUseCase{
		repo:      repo,
		auditRepo: auditRepo,
	}
}

func (uc *UpdateAttributeDefinitionUseCase) Execute(ctx context.Context, input UpdateAttributeDefinitionInput) error {
	// 1. Permiso exclusivo del Dueño
	if input.ActorRole != "dueño" {
		return apperrors.New(apperrors.CodePermissionDenied)
	}

	// 2. Obtener definición actual
	current, err := uc.repo.GetAttributeDefinition(ctx, input.ProductTypeID, input.AttributeCode)
	if err != nil {
		return err
	}

	var newOptionsJSON json.RawMessage
	if current.DataType == domain.DataTypeEnum {
		var oldOptions []string
		if len(current.Options) > 0 {
			if err := json.Unmarshal(current.Options, &oldOptions); err != nil {
				return apperrors.NewWithMessage(apperrors.CodeInternalError, "error leyendo opciones actuales")
			}
		}

		// Crear conjunto de opciones nuevas normalizadas
		newSet := make(map[string]bool)
		var cleanOptions []string
		for _, opt := range input.Options {
			norm := domain.NormalizeText(opt)
			if norm != "" && !newSet[norm] {
				newSet[norm] = true
				cleanOptions = append(cleanOptions, norm)
			}
		}

		// Verificar opciones eliminadas o renombradas: si alguna estaba en oldOptions y no en newSet
		for _, oldOpt := range oldOptions {
			normOld := domain.NormalizeText(oldOpt)
			if !newSet[normOld] {
				// La opción fue eliminada o renombrada. Verificar si está en uso por alguna variante
				count, err := uc.repo.CountVariantsUsingEnumOption(ctx, input.ProductTypeID, input.AttributeCode, normOld)
				if err != nil {
					return err
				}
				if count > 0 {
					return apperrors.New(apperrors.CodeEnumOptionInUse)
				}
			}
		}

		optsBytes, err := json.Marshal(cleanOptions)
		if err != nil {
			return err
		}
		newOptionsJSON = optsBytes
	} else {
		newOptionsJSON = current.Options
	}

	name := current.Name
	if input.Name != "" {
		name = input.Name
	}

	updatedDef := &domain.AttributeDefinition{
		ProductTypeID: input.ProductTypeID,
		AttributeCode: input.AttributeCode,
		Name:          name,
		Options:       newOptionsJSON,
		IsRequired:    input.IsRequired,
		DisplayOrder:  input.DisplayOrder,
	}

	if err := uc.repo.UpdateAttributeDefinition(ctx, updatedDef); err != nil {
		return err
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "attribute_definition.updated",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.IPAddress,
		UserAgent:  input.UserAgent,
		EntityType: "attribute_definition",
		EntityID:   input.ProductTypeID + "/" + input.AttributeCode,
		OldData: map[string]any{
			"name":        current.Name,
			"options":     string(current.Options),
			"is_required": current.IsRequired,
		},
		NewData: map[string]any{
			"name":        updatedDef.Name,
			"options":     string(newOptionsJSON),
			"is_required": updatedDef.IsRequired,
		},
	})

	return nil
}
