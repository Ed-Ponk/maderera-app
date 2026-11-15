package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
	apperrors "maderera/backend/platform/errors"
)

type RevokeSessionsInput struct {
	TargetUserID uuid.UUID
	ActorID      uuid.UUID
	ActorRole    string
	ClientIP     string
	UserAgent    string
}

type RevokeSessionsUseCase struct {
	userRepo  repositories.UserRepository
	tokenRepo repositories.RefreshTokenRepository
	auditRepo auditRepos.AuditRepository
}

func NewRevokeSessionsUseCase(
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo auditRepos.AuditRepository,
) *RevokeSessionsUseCase {
	return &RevokeSessionsUseCase{
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		auditRepo: auditRepo,
	}
}

func (uc *RevokeSessionsUseCase) Execute(ctx context.Context, input RevokeSessionsInput) error {
	user, err := uc.userRepo.GetByID(ctx, input.TargetUserID)
	if err != nil || user == nil {
		return apperrors.New(apperrors.CodeNotFound)
	}

	newVersion, err := uc.userRepo.IncrementTokenVersion(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("error incrementando token_version: %w", err)
	}

	if err := uc.tokenRepo.RevokeAllForUser(ctx, user.ID); err != nil {
		return fmt.Errorf("error revocando tokens de usuario: %w", err)
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "auth.sessions_revoked",
		ActorID:    &input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.ClientIP,
		UserAgent:  input.UserAgent,
		EntityType: "user",
		EntityID:   user.ID.String(),
		NewData: map[string]interface{}{
			"new_token_version": newVersion,
			"revoked_all":       true,
		},
	})

	return nil
}
