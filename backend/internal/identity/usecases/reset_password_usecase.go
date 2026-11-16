package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
	apperrors "maderera/backend/platform/errors"
)

type ResetPasswordInput struct {
	TargetUserID uuid.UUID
	ActorID      uuid.UUID
	ActorRole    string
	ClientIP     string
	UserAgent    string
}

type ResetPasswordUseCase struct {
	userRepo  repositories.UserRepository
	auditRepo auditRepos.AuditRepository
}

func NewResetPasswordUseCase(
	userRepo repositories.UserRepository,
	auditRepo auditRepos.AuditRepository,
) *ResetPasswordUseCase {
	return &ResetPasswordUseCase{
		userRepo:  userRepo,
		auditRepo: auditRepo,
	}
}

func (uc *ResetPasswordUseCase) Execute(ctx context.Context, input ResetPasswordInput) (string, error) {
	user, err := uc.userRepo.GetByID(ctx, input.TargetUserID)
	if err != nil || user == nil {
		return "", apperrors.New(apperrors.CodeNotFound)
	}

	tempPassword, err := auth.GenerateSecureTemporaryPassword()
	if err != nil {
		return "", fmt.Errorf("error generando contraseña temporal: %w", err)
	}

	hash, err := auth.HashPassword(tempPassword)
	if err != nil {
		return "", fmt.Errorf("error hasheando contraseña temporal: %w", err)
	}

	if err := uc.userRepo.ResetPassword(ctx, user.ID, hash); err != nil {
		return "", fmt.Errorf("error reseteando contraseña en repositorio: %w", err)
	}

	beforeDiff := map[string]interface{}{
		"must_change_password": user.MustChangePassword,
		"token_version":        user.TokenVersion,
	}
	afterDiff := map[string]interface{}{
		"must_change_password": true,
		"token_version":        user.TokenVersion + 1,
		"password_hash":        hash,
		"temporary_password":   tempPassword,
	}

	actorInfo := &auditDomain.ActorInfo{
		ID:        &input.ActorID,
		Role:      input.ActorRole,
		IPAddress: input.ClientIP,
		UserAgent: input.UserAgent,
	}

	entry := auditDomain.BuildEntryFromDiff(
		"user.password_reset",
		actorInfo,
		"user",
		user.ID.String(),
		nil,
		beforeDiff,
		afterDiff,
	)

	_ = uc.auditRepo.Insert(ctx, entry)

	return tempPassword, nil
}
