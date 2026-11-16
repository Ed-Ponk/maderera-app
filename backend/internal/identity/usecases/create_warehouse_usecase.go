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

type CreateWarehouseInput struct {
	Code      string
	Name      string
	Address   string
	IsMain    bool
	ActorID   uuid.UUID
	ActorRole string
	ClientIP  string
	UserAgent string
}

type CreateWarehouseUseCase struct {
	warehouseRepo repositories.WarehouseRepository
	auditRepo     auditRepos.AuditRepository
}

func NewCreateWarehouseUseCase(
	warehouseRepo repositories.WarehouseRepository,
	auditRepo auditRepos.AuditRepository,
) *CreateWarehouseUseCase {
	return &CreateWarehouseUseCase{
		warehouseRepo: warehouseRepo,
		auditRepo:     auditRepo,
	}
}

func (uc *CreateWarehouseUseCase) Execute(ctx context.Context, input CreateWarehouseInput) (*domain.Warehouse, error) {
	code := strings.ToUpper(strings.TrimSpace(input.Code))
	name := strings.TrimSpace(input.Name)
	if code == "" || name == "" {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "El código y el nombre de la sede son obligatorios.")
	}

	if err := domain.ValidateWarehouseCode(code); err != nil {
		return nil, apperrors.NewWithMessage(apperrors.CodeInvalidInput, err.Error())
	}

	newW := &domain.Warehouse{
		ID:       uuid.New(),
		Code:     code,
		Name:     name,
		Address:  strings.TrimSpace(input.Address),
		IsMain:   input.IsMain,
		IsActive: true,
	}

	if err := uc.warehouseRepo.Create(ctx, newW); err != nil {
		return nil, fmt.Errorf("error creando sede en base de datos: %w", err)
	}

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	afterDiff := map[string]interface{}{
		"id":        newW.ID.String(),
		"code":      newW.Code,
		"name":      newW.Name,
		"address":   newW.Address,
		"is_main":   newW.IsMain,
		"is_active": newW.IsActive,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"warehouse.created",
		actorInfo,
		"warehouse",
		newW.ID.String(),
		&newW.ID,
		nil,
		afterDiff,
	)

	_ = uc.auditRepo.Insert(ctx, entry)

	return newW, nil
}
