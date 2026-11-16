package usecases_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/usecases"
	apperrors "maderera/backend/platform/errors"
)

func TestSetVariantPriceUseCase_PermissionsAndScope(t *testing.T) {
	variantID := uuid.New()
	paitaID := uuid.New()
	talaraID := uuid.New()

	mockRepo := &MockCatalogRepo{
		Variant: &domain.Variant{
			ID:            variantID,
			ProductTypeID: "tablon",
			IsActive:      true,
		},
		WarehouseActive: true,
	}

	uc := usecases.NewSetVariantPriceUseCase(mockRepo)

	// Caso 1: Rol sin permiso (ventas)
	err := uc.Execute(context.Background(), usecases.SetVariantPriceInput{
		VariantID:         variantID,
		WarehouseID:       paitaID,
		Price:             "12.50",
		ActorID:           uuid.New(),
		ActorRole:         "ventas",
		ActorWarehouseIDs: []uuid.UUID{paitaID},
	})
	if err == nil {
		t.Fatal("se esperaba error de permisos para ventas, pero fue nil")
	}
	var domErr *apperrors.DomainError
	if !errors.As(err, &domErr) || domErr.Code != apperrors.CodePermissionDenied {
		t.Errorf("esperado error %s, obtenido: %v", apperrors.CodePermissionDenied, err)
	}

	// Caso 2: Administrativo intentando sede fuera de su alcance
	err = uc.Execute(context.Background(), usecases.SetVariantPriceInput{
		VariantID:         variantID,
		WarehouseID:       talaraID,
		Price:             "12.50",
		ActorID:           uuid.New(),
		ActorRole:         "administrativo",
		ActorWarehouseIDs: []uuid.UUID{paitaID}, // Solo tiene Paita
	})
	if err == nil {
		t.Fatal("se esperaba error de alcance por sede para administrativo, pero fue nil")
	}
	if !errors.As(err, &domErr) || domErr.Code != apperrors.CodeWarehouseOutOfScope {
		t.Errorf("esperado error %s, obtenido: %v", apperrors.CodeWarehouseOutOfScope, err)
	}

	// Caso 3: Sede inactiva
	mockRepo.WarehouseActive = false
	err = uc.Execute(context.Background(), usecases.SetVariantPriceInput{
		VariantID:         variantID,
		WarehouseID:       paitaID,
		Price:             "12.50",
		ActorID:           uuid.New(),
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{},
	})
	if err == nil {
		t.Fatal("se esperaba error por sede inactiva, pero fue nil")
	}
	mockRepo.WarehouseActive = true

	// Caso 4: Variante inactiva
	mockRepo.Variant.IsActive = false
	err = uc.Execute(context.Background(), usecases.SetVariantPriceInput{
		VariantID:         variantID,
		WarehouseID:       paitaID,
		Price:             "12.50",
		ActorID:           uuid.New(),
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{},
	})
	if err == nil {
		t.Fatal("se esperaba error por variante inactiva, pero fue nil")
	}
	mockRepo.Variant.IsActive = true

	// Caso 5: Dueño con datos válidos -> Llama a SetVariantPriceAtomic con auditoría preparada
	err = uc.Execute(context.Background(), usecases.SetVariantPriceInput{
		VariantID:         variantID,
		WarehouseID:       paitaID,
		Price:             "12.50",
		ActorID:           uuid.New(),
		ActorRole:         "dueño",
		ActorWarehouseIDs: []uuid.UUID{},
	})
	if err != nil {
		t.Fatalf("error inesperado fijando precio: %v", err)
	}

	if !mockRepo.PriceAtomicCalled {
		t.Fatal("no se invocó SetVariantPriceAtomic")
	}
	if mockRepo.RecordedAuditEntry == nil {
		t.Fatal("la auditoría no fue enviada a la transacción atómica")
	}
	if mockRepo.RecordedAuditEntry.Action != "variant_price.updated" {
		t.Errorf("acción de auditoría inesperada: %s", mockRepo.RecordedAuditEntry.Action)
	}
}
