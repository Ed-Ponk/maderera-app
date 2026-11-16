package usecases

import (
	"context"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
	apperrors "maderera/backend/platform/errors"
)

type DeactivateUserInput struct {
	TargetUserID uuid.UUID
	ActorID      uuid.UUID
	ActorRole    string
	ClientIP     string
	UserAgent    string
}

type DeactivateUserUseCase struct {
	userRepo  repositories.UserRepository
	auditRepo auditRepos.AuditRepository
}

func NewDeactivateUserUseCase(
	userRepo repositories.UserRepository,
	auditRepo auditRepos.AuditRepository,
) *DeactivateUserUseCase {
	return &DeactivateUserUseCase{
		userRepo:  userRepo,
		auditRepo: auditRepo,
	}
}

func (uc *DeactivateUserUseCase) Execute(ctx context.Context, input DeactivateUserInput) error {
	user, err := uc.userRepo.GetByID(ctx, input.TargetUserID)
	if err != nil || user == nil {
		return apperrors.New(apperrors.CodeNotFound)
	}

	if err := uc.userRepo.DeactivateWithLastOwnerCheck(ctx, user.ID); err != nil {
		return err
	}

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"user.deactivated",
		actorInfo,
		"user",
		user.ID.String(),
		nil,
		map[string]interface{}{"is_active": true},
		map[string]interface{}{"is_active": false},
	)

	_ = uc.auditRepo.Insert(ctx, entry)
	return nil
}
