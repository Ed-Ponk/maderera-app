package usecases_test

import (
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/usecases"
	"maderera/backend/platform/db"
	apperrors "maderera/backend/platform/errors"
)

// MockCatalogRepo implementa CatalogRepository para pruebas unitarias de casos de uso
type MockCatalogRepo struct {
	Variant               *domain.Variant
	Defs                  []domain.AttributeDefinition
	CountEnumUsage        int
	CountVariantsByProd   int
	CountProductsByType   int
	WarehouseActive       bool
	Err                   error
	UpdatedAttributes     map[string]any
	UpdatedCanonicalKey   string
	UpdatedDef            *domain.AttributeDefinition
	PriceAtomicCalled     bool
	RecordedAuditEntry    *auditDomain.AuditEntry
}

func (m *MockCatalogRepo) ListProductTypes(ctx context.Context) ([]domain.ProductType, error) {
	return nil, m.Err
}
func (m *MockCatalogRepo) GetProductTypeByID(ctx context.Context, id string) (*domain.ProductType, error) {
	return &domain.ProductType{ID: id, IsActive: true}, m.Err
}
func (m *MockCatalogRepo) DeactivateProductType(ctx context.Context, id string) error {
	return m.Err
}
func (m *MockCatalogRepo) CountActiveProductsByType(ctx context.Context, typeID string) (int, error) {
	return m.CountProductsByType, m.Err
}
func (m *MockCatalogRepo) ListAttributeDefinitions(ctx context.Context, productTypeID string) ([]domain.AttributeDefinition, error) {
	return m.Defs, m.Err
}
func (m *MockCatalogRepo) GetAttributeDefinition(ctx context.Context, productTypeID, attributeCode string) (*domain.AttributeDefinition, error) {
	for _, d := range m.Defs {
		if d.ProductTypeID == productTypeID && d.AttributeCode == attributeCode {
			return &d, nil
		}
	}
	return nil, apperrors.New(apperrors.CodeNotFound)
}
func (m *MockCatalogRepo) UpdateAttributeDefinition(ctx context.Context, def *domain.AttributeDefinition) error {
	m.UpdatedDef = def
	return m.Err
}
func (m *MockCatalogRepo) CountVariantsUsingEnumOption(ctx context.Context, productTypeID, attributeCode, option string) (int, error) {
	return m.CountEnumUsage, m.Err
}
func (m *MockCatalogRepo) ListProducts(ctx context.Context, productTypeID string) ([]domain.Product, error) {
	return nil, m.Err
}
func (m *MockCatalogRepo) GetProductByID(ctx context.Context, id uuid.UUID) (*domain.Product, error) {
	return &domain.Product{ID: id, ProductTypeID: "tablon", IsActive: true}, m.Err
}
func (m *MockCatalogRepo) CreateProduct(ctx context.Context, p *domain.Product) error {
	return m.Err
}
func (m *MockCatalogRepo) UpdateProduct(ctx context.Context, id uuid.UUID, name, description string) error {
	return m.Err
}
func (m *MockCatalogRepo) DeactivateProduct(ctx context.Context, id uuid.UUID) error {
	return m.Err
}
func (m *MockCatalogRepo) ActivateProduct(ctx context.Context, id uuid.UUID) error {
	return m.Err
}
func (m *MockCatalogRepo) CountActiveVariantsByProduct(ctx context.Context, productID uuid.UUID) (int, error) {
	return m.CountVariantsByProd, m.Err
}
func (m *MockCatalogRepo) ListVariants(ctx context.Context, productTypeID string, productID *uuid.UUID, activeOnly bool) ([]domain.Variant, error) {
	return nil, m.Err
}
func (m *MockCatalogRepo) GetVariantByID(ctx context.Context, id uuid.UUID) (*domain.Variant, error) {
	if m.Variant != nil {
		return m.Variant, nil
	}
	return nil, apperrors.New(apperrors.CodeVariantNotFound)
}
func (m *MockCatalogRepo) CreateVariant(ctx context.Context, v *domain.Variant) error {
	return m.Err
}
func (m *MockCatalogRepo) UpdateVariantAttributes(ctx context.Context, id uuid.UUID, attributes map[string]any, canonicalKey string) error {
	m.UpdatedAttributes = attributes
	m.UpdatedCanonicalKey = canonicalKey
	return m.Err
}
func (m *MockCatalogRepo) DeactivateVariant(ctx context.Context, id uuid.UUID) error {
	return m.Err
}
func (m *MockCatalogRepo) ActivateVariant(ctx context.Context, id uuid.UUID) error {
	return m.Err
}
func (m *MockCatalogRepo) GetPricesByVariantIDs(ctx context.Context, variantIDs []uuid.UUID, warehouseIDs []uuid.UUID) (map[uuid.UUID][]domain.PriceView, error) {
	return nil, m.Err
}
func (m *MockCatalogRepo) SetVariantPriceAtomic(ctx context.Context, variantID, warehouseID uuid.UUID, pricePEN *big.Rat, actorID *uuid.UUID, auditEntry *auditDomain.AuditEntry) error {
	m.PriceAtomicCalled = true
	m.RecordedAuditEntry = auditEntry
	return m.Err
}
func (m *MockCatalogRepo) IsWarehouseActive(ctx context.Context, warehouseID uuid.UUID) (bool, error) {
	return m.WarehouseActive, m.Err
}

// MockAuditRepo
type MockAuditRepo struct {
	Entries []*auditDomain.AuditEntry
}

func (m *MockAuditRepo) Insert(ctx context.Context, entry *auditDomain.AuditEntry) error {
	m.Entries = append(m.Entries, entry)
	return nil
}
func (m *MockAuditRepo) InsertTx(ctx context.Context, tx db.Tx, entry *auditDomain.AuditEntry) error {
	m.Entries = append(m.Entries, entry)
	return nil
}

// StubMovementChecker
type StubMovementChecker struct {
	hasMovements bool
	err          error
}

func (s *StubMovementChecker) HasMovements(ctx context.Context, variantID uuid.UUID) (bool, error) {
	return s.hasMovements, s.err
}

func TestUpdateVariantUseCase_RejectsWhenMovementsExist(t *testing.T) {
	variantID := uuid.New()
	mockRepo := &MockCatalogRepo{
		Variant: &domain.Variant{
			ID:            variantID,
			ProductTypeID: "tablon",
			IsActive:      true,
			Attributes:    map[string]any{"especie": "tornillo"},
		},
	}
	mockAudit := &MockAuditRepo{}

	// Doble de prueba con movimientos = true
	stubChecker := &StubMovementChecker{hasMovements: true}

	uc := usecases.NewUpdateVariantUseCase(mockRepo, stubChecker, mockAudit)

	input := usecases.UpdateVariantInput{
		VariantID:  variantID,
		Attributes: map[string]any{"especie": "cedro"},
		ActorID:    uuid.New(),
		ActorRole:  "dueño",
	}

	_, err := uc.Execute(context.Background(), input)
	if err == nil {
		t.Fatal("se esperaba error al actualizar variante con movimientos históricos, pero fue nil")
	}

	var domErr *apperrors.DomainError
	if !errors.As(err, &domErr) {
		t.Fatalf("se esperaba un DomainError, obtenido: %T (%v)", err, err)
	}

	if domErr.Code != apperrors.CodeVariantHasMovements {
		t.Errorf("código de error esperado '%s', obtenido '%s'", apperrors.CodeVariantHasMovements, domErr.Code)
	}
}

func TestUpdateVariantUseCase_SucceedsWhenNoMovements(t *testing.T) {
	variantID := uuid.New()
	mockRepo := &MockCatalogRepo{
		Variant: &domain.Variant{
			ID:            variantID,
			ProductTypeID: "tablon",
			IsActive:      true,
			Attributes:    map[string]any{"especie": "tornillo"},
		},
		Defs: []domain.AttributeDefinition{
			{ProductTypeID: "tablon", AttributeCode: "especie", Name: "Especie", DataType: domain.DataTypeText, IsRequired: true},
		},
	}
	mockAudit := &MockAuditRepo{}
	stubChecker := &StubMovementChecker{hasMovements: false}

	uc := usecases.NewUpdateVariantUseCase(mockRepo, stubChecker, mockAudit)

	input := usecases.UpdateVariantInput{
		VariantID:  variantID,
		Attributes: map[string]any{"especie": "cedro"},
		ActorID:    uuid.New(),
		ActorRole:  "dueño",
	}

	updated, err := uc.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("error inesperado actualizando variante: %v", err)
	}

	if updated.Attributes["especie"] != "cedro" {
		t.Errorf("atributo esperado 'cedro', obtenido: %v", updated.Attributes["especie"])
	}

	if len(mockAudit.Entries) != 1 {
		t.Errorf("esperada 1 entrada de auditoría, obtenidas: %d", len(mockAudit.Entries))
	}
}
