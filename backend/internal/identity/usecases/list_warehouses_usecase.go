package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
)

type ListWarehousesUseCase struct {
	warehouseRepo repositories.WarehouseRepository
	userRepo      repositories.UserRepository
}

func NewListWarehousesUseCase(
	warehouseRepo repositories.WarehouseRepository,
	userRepo repositories.UserRepository,
) *ListWarehousesUseCase {
	return &ListWarehousesUseCase{
		warehouseRepo: warehouseRepo,
		userRepo:      userRepo,
	}
}

// ListMyWarehouses retorna las sedes a las que tiene acceso el actor autenticado.
// Para el Dueño, retorna todas las sedes activas. Para otros roles, retorna únicamente
// las sedes activas asignadas a su usuario.
func (uc *ListWarehousesUseCase) ListMyWarehouses(ctx context.Context, userID uuid.UUID, role string) ([]domain.Warehouse, error) {
	if role == "dueño" {
		return uc.warehouseRepo.ListActive(ctx)
	}

	assignedIDs, err := uc.userRepo.GetUserWarehouses(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo sedes asignadas: %w", err)
	}

	activeWarehouses, err := uc.warehouseRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("error listando sedes activas: %w", err)
	}

	assignedSet := make(map[uuid.UUID]bool)
	for _, id := range assignedIDs {
		assignedSet[id] = true
	}

	var result []domain.Warehouse
	for _, w := range activeWarehouses {
		if assignedSet[w.ID] {
			result = append(result, w)
		}
	}

	return result, nil
}

// ListAllWarehouses lista todas las sedes (activas e inactivas) para administración exclusiva del Dueño.
func (uc *ListWarehousesUseCase) ListAllWarehouses(ctx context.Context) ([]domain.Warehouse, error) {
	return uc.warehouseRepo.ListAll(ctx)
}
