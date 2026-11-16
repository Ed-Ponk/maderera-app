package usecases

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
	apperrors "maderera/backend/platform/errors"
)

type UpdateWarehouseInput struct {
	WarehouseID uuid.UUID
	Name        string
	Address     string
	IsActive    bool
	ActorID     uuid.UUID
	ActorRole   string
	ClientIP    string
	UserAgent   string
}

type UpdateWarehouseUseCase struct {
	warehouseRepo repositories.WarehouseRepository
	auditRepo     auditRepos.AuditRepository
}

func NewUpdateWarehouseUseCase(
	warehouseRepo repositories.WarehouseRepository,
	auditRepo auditRepos.AuditRepository,
) *UpdateWarehouseUseCase {
	return &UpdateWarehouseUseCase{
		warehouseRepo: warehouseRepo,
		auditRepo:     auditRepo,
	}
}

func (uc *UpdateWarehouseUseCase) Execute(ctx context.Context, input UpdateWarehouseInput) (*domain.Warehouse, error) {
	curr, err := uc.warehouseRepo.GetByID(ctx, input.WarehouseID)
	if err != nil || curr == nil {
		return nil, apperrors.New(apperrors.CodeNotFound)
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = curr.Name
	}
	address := strings.TrimSpace(input.Address)

	beforeDiff := map[string]interface{}{
		"name":      curr.Name,
		"address":   curr.Address,
		"is_active": curr.IsActive,
	}

	if err := uc.warehouseRepo.Update(ctx, curr.ID, name, address, input.IsActive); err != nil {
		return nil, fmt.Errorf("error actualizando sede en repositorio: %w", err)
	}

	curr.Name = name
	curr.Address = address
	curr.IsActive = input.IsActive

	afterDiff := map[string]interface{}{
		"name":      curr.Name,
		"address":   curr.Address,
		"is_active": curr.IsActive,
	}

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"warehouse.updated",
		actorInfo,
		"warehouse",
		curr.ID.String(),
		&curr.ID,
		beforeDiff,
		afterDiff,
	)

	_ = uc.auditRepo.Insert(ctx, entry)

	return curr, nil
}
