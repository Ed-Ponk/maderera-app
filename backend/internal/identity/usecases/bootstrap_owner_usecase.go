package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
)

type BootstrapOwnerUseCase struct {
	userRepo      repositories.UserRepository
	warehouseRepo repositories.WarehouseRepository
	auditRepo     auditRepos.AuditRepository
}

func NewBootstrapOwnerUseCase(
	userRepo repositories.UserRepository,
	warehouseRepo repositories.WarehouseRepository,
	auditRepo auditRepos.AuditRepository,
) *BootstrapOwnerUseCase {
	return &BootstrapOwnerUseCase{
		userRepo:      userRepo,
		warehouseRepo: warehouseRepo,
		auditRepo:     auditRepo,
	}
}

func (uc *BootstrapOwnerUseCase) Execute(ctx context.Context, email, password, fullName string) error {
	count, err := uc.userRepo.Count(ctx)
	if err != nil {
		return fmt.Errorf("error verificando conteo de usuarios: %w", err)
	}

	if count > 0 {
		// La base ya contiene usuarios, no se reaplica la variable inicial
		return nil
	}

	if email == "" || password == "" {
		return nil
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("error hasheando contrasena de dueno inicial: %w", err)
	}

	ownerID := uuid.New()
	owner := &domain.User{
		ID:                 ownerID,
		Email:              email,
		FullName:           fullName,
		PasswordHash:       hash,
		RoleID:             "dueño",
		IsActive:           true,
		MustChangePassword: true,
		TokenVersion:       1,
	}

	if err := uc.userRepo.Create(ctx, owner); err != nil {
		return fmt.Errorf("error creando usuario dueno inicial: %w", err)
	}

	// Asignar todas las sedes activas al Dueño
	warehouses, err := uc.warehouseRepo.ListActive(ctx)
	if err == nil && len(warehouses) > 0 {
		var wIDs []uuid.UUID
		for _, w := range warehouses {
			wIDs = append(wIDs, w.ID)
		}
		_ = uc.userRepo.AssignUserWarehouses(ctx, ownerID, wIDs)
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "auth.owner_bootstrapped",
		ActorID:    &ownerID,
		ActorRole:  "dueño",
		EntityType: "user",
		EntityID:   ownerID.String(),
		NewData: map[string]interface{}{
			"email":                email,
			"must_change_password": true,
		},
	})

	return nil
}
