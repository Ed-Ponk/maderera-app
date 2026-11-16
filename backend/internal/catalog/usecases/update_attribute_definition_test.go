package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/usecases"
	apperrors "maderera/backend/platform/errors"
)

func TestUpdateAttributeDefinition_RejectsRenameOrDeleteWhenOptionInUse(t *testing.T) {
	// Definición con opciones "comercial" y "selecta"
	mockRepo := &MockCatalogRepo{
		Defs: []domain.AttributeDefinition{
			{
				ProductTypeID: "tablon",
				AttributeCode: "calidad",
				Name:          "Calidad",
				DataType:      domain.DataTypeEnum,
				Options:       json.RawMessage(`["comercial", "selecta"]`),
				IsRequired:    true,
			},
		},
		CountEnumUsage: 5, // 5 variantes están usando "selecta"
	}
	mockAudit := &MockAuditRepo{}

	uc := usecases.NewUpdateAttributeDefinitionUseCase(mockRepo, mockAudit)

	// Intento de renombrar "selecta" a "primera" (lo que elimina "selecta" y agrega "primera")
	input := usecases.UpdateAttributeDefinitionInput{
		ProductTypeID: "tablon",
		AttributeCode: "calidad",
		Name:          "Calidad Modificada",
		Options:       []string{"comercial", "primera"},
		IsRequired:    true,
		ActorID:       uuid.New(),
		ActorRole:     "dueño",
	}

	err := uc.Execute(context.Background(), input)
	if err == nil {
		t.Fatal("se esperaba error al eliminar/renombrar opción en uso, pero fue nil")
	}

	var domErr *apperrors.DomainError
	if !errors.As(err, &domErr) {
		t.Fatalf("se esperaba un DomainError, obtenido: %T (%v)", err, err)
	}

	if domErr.Code != apperrors.CodeEnumOptionInUse {
		t.Errorf("código esperado '%s', obtenido '%s'", apperrors.CodeEnumOptionInUse, domErr.Code)
	}
}

func TestUpdateAttributeDefinition_AllowsAddingOption(t *testing.T) {
	mockRepo := &MockCatalogRepo{
		Defs: []domain.AttributeDefinition{
			{
				ProductTypeID: "tablon",
				AttributeCode: "calidad",
				Name:          "Calidad",
				DataType:      domain.DataTypeEnum,
				Options:       json.RawMessage(`["comercial", "selecta"]`),
				IsRequired:    true,
			},
		},
		CountEnumUsage: 0,
	}
	mockAudit := &MockAuditRepo{}

	uc := usecases.NewUpdateAttributeDefinitionUseCase(mockRepo, mockAudit)

	// Agregar opción "extra"
	input := usecases.UpdateAttributeDefinitionInput{
		ProductTypeID: "tablon",
		AttributeCode: "calidad",
		Name:          "Calidad",
		Options:       []string{"comercial", "selecta", "extra"},
		IsRequired:    true,
		ActorID:       uuid.New(),
		ActorRole:     "dueño",
	}

	err := uc.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("error inesperado al agregar opción de enum: %v", err)
	}

	if mockRepo.UpdatedDef == nil {
		t.Fatal("no se invocó UpdateAttributeDefinition en el repo")
	}

	var savedOpts []string
	if err := json.Unmarshal(mockRepo.UpdatedDef.Options, &savedOpts); err != nil {
		t.Fatalf("error leyendo opciones guardadas: %v", err)
	}

	if len(savedOpts) != 3 {
		t.Errorf("se esperaban 3 opciones, obtenidas: %v", savedOpts)
	}
}
