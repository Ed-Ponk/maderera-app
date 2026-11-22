package usecases

import (
	"context"

	"github.com/google/uuid"

	catalogdomain "maderera/backend/internal/catalog/domain"
	inventoryusecases "maderera/backend/internal/inventory/usecases"
)

type CatalogReader interface {
	ListVariants(ctx context.Context, productTypeID string, productID *uuid.UUID, activeOnly bool) ([]catalogdomain.Variant, error)
}

type InventoryReader interface {
	HasOpeningForVariants(ctx context.Context, warehouseID uuid.UUID, variantIDs []uuid.UUID) (bool, error)
}

type InventoryOpeningExecutor interface {
	Execute(ctx context.Context, input inventoryusecases.ImportOpeningInput) (*inventoryusecases.ImportOpeningResult, error)
}

type WarehouseLocker interface {
	LockWarehouse(ctx context.Context, warehouseID uuid.UUID) error
}
