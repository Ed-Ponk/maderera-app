package usecases

import (
	"context"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
)

type ListUsersUseCase struct {
	userRepo repositories.UserRepository
}

func NewListUsersUseCase(userRepo repositories.UserRepository) *ListUsersUseCase {
	return &ListUsersUseCase{userRepo: userRepo}
}

func (uc *ListUsersUseCase) Execute(ctx context.Context) ([]domain.UserWithWarehouses, error) {
	return uc.userRepo.ListUsersWithWarehouses(ctx)
}
