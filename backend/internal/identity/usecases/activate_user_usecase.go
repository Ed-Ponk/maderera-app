package usecases

import (
	"context"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
	apperrors "maderera/backend/platform/errors"
)

type ActivateUserInput struct {
	TargetUserID uuid.UUID
	ActorID      uuid.UUID
	ActorRole    string
	ClientIP     string
	UserAgent    string
}

type ActivateUserUseCase struct {
	userRepo  repositories.UserRepository
	auditRepo auditRepos.AuditRepository
}

func NewActivateUserUseCase(
	userRepo repositories.UserRepository,
	auditRepo auditRepos.AuditRepository,
) *ActivateUserUseCase {
	return &ActivateUserUseCase{
		userRepo:  userRepo,
		auditRepo: auditRepo,
	}
}

func (uc *ActivateUserUseCase) Execute(ctx context.Context, input ActivateUserInput) error {
	user, err := uc.userRepo.GetByID(ctx, input.TargetUserID)
	if err != nil || user == nil {
		return apperrors.New(apperrors.CodeNotFound)
	}

	if err := uc.userRepo.ActivateUser(ctx, user.ID); err != nil {
		return err
	}

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"user.activated",
		actorInfo,
		"user",
		user.ID.String(),
		nil,
		map[string]interface{}{"is_active": false},
		map[string]interface{}{"is_active": true},
	)

	_ = uc.auditRepo.Insert(ctx, entry)
	return nil
}
