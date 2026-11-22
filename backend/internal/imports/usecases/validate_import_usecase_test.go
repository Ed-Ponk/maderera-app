package usecases_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	catalogdomain "maderera/backend/internal/catalog/domain"
	identitydomain "maderera/backend/internal/identity/domain"
	"maderera/backend/internal/imports/domain"
	"maderera/backend/internal/imports/usecases"
	apperrors "maderera/backend/platform/errors"
)

// Mock BatchRepository
type mockBatchRepo struct {
	batches map[uuid.UUID]*domain.ImportBatch
	rows    map[uuid.UUID][]domain.ImportBatchRow
}

func newMockBatchRepo() *mockBatchRepo {
	return &mockBatchRepo{
		batches: make(map[uuid.UUID]*domain.ImportBatch),
		rows:    make(map[uuid.UUID][]domain.ImportBatchRow),
	}
}

func (m *mockBatchRepo) CreateBatch(ctx context.Context, batch *domain.ImportBatch) error {
	m.batches[batch.ID] = batch
	return nil
}

func (m *mockBatchRepo) GetBatchByID(ctx context.Context, id uuid.UUID) (*domain.ImportBatch, error) {
	b, ok := m.batches[id]
	if !ok {
		return nil, apperrors.New(apperrors.CodeNotFound)
	}
	return b, nil
}

func (m *mockBatchRepo) IsFileHashConfirmed(ctx context.Context, warehouseID uuid.UUID, fileHash string) (bool, error) {
	for _, b := range m.batches {
		if b.WarehouseID == warehouseID && b.FileHash == fileHash && b.Status == domain.BatchStatusConfirmado {
			return true, nil
		}
	}
	return false, nil
}

func (m *mockBatchRepo) CreateBatchRows(ctx context.Context, rows []domain.ImportBatchRow) error {
	for _, r := range rows {
		// Validar CHECK constraint chk_import_batch_rows_error_message en memoria
		if r.Status == domain.RowStatusError {
			if r.ErrorMessage == nil || len(*r.ErrorMessage) == 0 {
				return fmt.Errorf("violacion de chk_import_batch_rows_error_message: status=error pero error_message es nulo o vacio")
			}
		} else {
			if r.ErrorMessage != nil {
				return fmt.Errorf("violacion de chk_import_batch_rows_error_message: status!=error pero error_message no es nulo")
			}
		}
		m.rows[r.BatchID] = append(m.rows[r.BatchID], r)
	}
	return nil
}

func (m *mockBatchRepo) GetBatchRows(ctx context.Context, batchID uuid.UUID) ([]domain.ImportBatchRow, error) {
	return m.rows[batchID], nil
}

func (m *mockBatchRepo) GetBatchSummary(ctx context.Context, batchID uuid.UUID) (*domain.ImportSummary, error) {
	var summary domain.ImportSummary
	for _, r := range m.rows[batchID] {
		summary.TotalRows++
		if r.Status == domain.RowStatusValida || r.Status == domain.RowStatusImportada {
			summary.ValidRows++
			if r.Quantity != nil {
				summary.TotalPieces += *r.Quantity
			}
		} else if r.Status == domain.RowStatusError {
			summary.ErrorRows++
		}
	}
	return &summary, nil
}

func (m *mockBatchRepo) UpdateBatchStatus(ctx context.Context, batchID uuid.UUID, status domain.BatchStatus, confirmedBy *uuid.UUID, movementDocID *uuid.UUID) error {
	b, ok := m.batches[batchID]
	if !ok {
		return apperrors.New(apperrors.CodeNotFound)
	}
	b.Status = status
	if confirmedBy != nil {
		b.ConfirmedBy = confirmedBy
		now := time.Now()
		b.ConfirmedAt = &now
	}
	if movementDocID != nil {
		b.MovementDocumentID = movementDocID
	}
	return nil
}

func (m *mockBatchRepo) UpdateBatchRowsStatus(ctx context.Context, batchID uuid.UUID, status domain.RowStatus) error {
	for i := range m.rows[batchID] {
		m.rows[batchID][i].Status = status
	}
	return nil
}

// Mock CatalogReader
type mockCatalogReader struct {
	variants []catalogdomain.Variant
}

func (m *mockCatalogReader) ListVariants(ctx context.Context, productTypeID string, productID *uuid.UUID, activeOnly bool) ([]catalogdomain.Variant, error) {
	return m.variants, nil
}

// Mock InventoryReader
type mockInventoryReader struct {
	hasOpeningFn func(warehouseID uuid.UUID, variantIDs []uuid.UUID) bool
}

func (m *mockInventoryReader) HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error) {
	if m.hasOpeningFn != nil {
		return m.hasOpeningFn(warehouseID, variantIDs), nil
	}
	return false, nil
}

func TestValidateImportUseCase_RBAC_And_Scope(t *testing.T) {
	repo := newMockBatchRepo()
	cat := &mockCatalogReader{}
	inv := &mockInventoryReader{}
	uc := usecases.NewValidateImportUseCase(repo, cat, inv)

	ctx := context.Background()
	whID := uuid.New()

	// 1. Rol no autorizado (ventas) -> 403 PermissionDenied
	res, err := uc.Execute(ctx, usecases.ValidateImportInput{
		ActorID:           uuid.New(),
		ActorRole:         identitydomain.RoleVentas,
		ActorWarehouseIDs: []uuid.UUID{whID},
		WarehouseID:       whID,
		FileName:          "apertura.csv",
		FileBytes:         []byte("dummy"),
	})
	if err == nil {
		t.Fatalf("se esperaba error 403 para rol ventas, obtuvo nil")
	}
	if appErr, ok := err.(*apperrors.DomainError); !ok || appErr.Code != apperrors.CodePermissionDenied {
		t.Errorf("codigo esperado %s, obtuvo %v", apperrors.CodePermissionDenied, err)
	}
	if res != nil {
		t.Errorf("resultado esperado nil")
	}

	// 2. Sede fuera de alcance para administrativo -> 403 WarehouseOutOfScope
	otherWhID := uuid.New()
	res, err = uc.Execute(ctx, usecases.ValidateImportInput{
		ActorID:           uuid.New(),
		ActorRole:         identitydomain.RoleAdministrativo,
		ActorWarehouseIDs: []uuid.UUID{otherWhID},
		WarehouseID:       whID,
		FileName:          "apertura.csv",
		FileBytes:         []byte("dummy"),
	})
	if err == nil {
		t.Fatalf("se esperaba error para sede fuera de alcance")
	}
	if appErr, ok := err.(*apperrors.DomainError); !ok || appErr.Code != apperrors.CodeWarehouseOutOfScope {
		t.Errorf("codigo esperado %s, obtuvo %v", apperrors.CodeWarehouseOutOfScope, err)
	}
}

func TestValidateImportUseCase_Success_And_RowCheckConstraints(t *testing.T) {
	repo := newMockBatchRepo()
	whID := uuid.New()
	varID := uuid.New()

	cat := &mockCatalogReader{
		variants: []catalogdomain.Variant{
			{
				ID:            varID,
				ProductTypeID: "tablon",
				CanonicalKey:  "tablon:tornillo:2:8:10",
				Attributes: map[string]any{
					"especie": "tornillo",
					"espesor": 2.0,
					"ancho":   8.0,
					"largo":   10.0,
				},
				IsActive: true,
			},
		},
	}
	inv := &mockInventoryReader{}
	uc := usecases.NewValidateImportUseCase(repo, cat, inv)

	ctx := context.Background()
	csvContent := `tipo_producto,especie,espesor,ancho,largo,cantidad,costo_unitario
tablon,tornillo,2,8,10,40,9.50
`
	res, err := uc.Execute(ctx, usecases.ValidateImportInput{
		ActorID:           uuid.New(),
		ActorRole:         identitydomain.RoleDueno,
		ActorWarehouseIDs: []uuid.UUID{whID},
		WarehouseID:       whID,
		BusinessDate:      time.Now(),
		FileName:          "apertura_valida.csv",
		FileBytes:         []byte(csvContent),
	})
	if err != nil {
		t.Fatalf("Execute fallo: %v", err)
	}

	if res.Status != domain.BatchStatusVistaPrevia {
		t.Errorf("status esperado 'vista_previa', obtuvo '%s'", res.Status)
	}
	if res.ValidRows != 1 || res.ErrorRows != 0 {
		t.Errorf("filas esperadas 1 valida / 0 errores, obtuvo valid=%d error=%d", res.ValidRows, res.ErrorRows)
	}
}

func TestValidateImportUseCase_OpeningAlreadyExists(t *testing.T) {
	repo := newMockBatchRepo()
	whID := uuid.New()
	varID := uuid.New()

	cat := &mockCatalogReader{
		variants: []catalogdomain.Variant{
			{
				ID:            varID,
				ProductTypeID: "tablon",
				CanonicalKey:  "tablon:tornillo:2:8:10",
				Attributes: map[string]any{
					"especie": "tornillo",
					"espesor": 2.0,
					"ancho":   8.0,
					"largo":   10.0,
				},
				IsActive: true,
			},
		},
	}
	// Simular que ya existe apertura para esta variante en la sede
	inv := &mockInventoryReader{
		hasOpeningFn: func(warehouseID uuid.UUID, variantIDs []uuid.UUID) bool {
			return true
		},
	}
	uc := usecases.NewValidateImportUseCase(repo, cat, inv)

	ctx := context.Background()
	csvContent := `tipo_producto,especie,espesor,ancho,largo,cantidad,costo_unitario
tablon,tornillo,2,8,10,40,9.50
`
	res, err := uc.Execute(ctx, usecases.ValidateImportInput{
		ActorID:           uuid.New(),
		ActorRole:         identitydomain.RoleDueno,
		ActorWarehouseIDs: []uuid.UUID{whID},
		WarehouseID:       whID,
		BusinessDate:      time.Now(),
		FileName:          "apertura_duplicada.csv",
		FileBytes:         []byte(csvContent),
	})
	if err != nil {
		t.Fatalf("Execute fallo: %v", err)
	}

	if res.Status != domain.BatchStatusFallido {
		t.Errorf("status esperado 'fallido' por apertura existente, obtuvo '%s'", res.Status)
	}
	if res.ErrorRows != 1 {
		t.Errorf("se esperaba 1 fila con error, obtuvo %d", res.ErrorRows)
	}
	if len(res.Errors) > 0 && res.Errors[0].ErrorCode != "opening_already_exists" {
		t.Errorf("codigo de error esperado 'opening_already_exists', obtuvo '%s'", res.Errors[0].ErrorCode)
	}
}
