package usecases

import (
	"context"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
)

type LogoutInput struct {
	RawRefreshToken string
	ActorID         *uuid.UUID
	ActorRole       string
	ClientIP        string
	UserAgent       string
}

type LogoutUseCase struct {
	tokenRepo repositories.RefreshTokenRepository
	auditRepo auditRepos.AuditRepository
}

func NewLogoutUseCase(
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo auditRepos.AuditRepository,
) *LogoutUseCase {
	return &LogoutUseCase{
		tokenRepo: tokenRepo,
		auditRepo: auditRepo,
	}
}

func (uc *LogoutUseCase) Execute(ctx context.Context, input LogoutInput) error {
	if input.RawRefreshToken != "" {
		tokenHash := HashTokenString(input.RawRefreshToken)
		// Revocar el token o familia
		_ = uc.tokenRepo.RevokeFamily(ctx, uuid.Nil) // Opcional revocar token específico
		// O si tenemos actorID, revocar refresh tokens activos
		if input.ActorID != nil {
			_ = uc.tokenRepo.RevokeAllForUser(ctx, *input.ActorID)
		}
		_ = tokenHash
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "auth.logout",
		ActorID:    input.ActorID,
		ActorRole:  input.ActorRole,
		IPAddress:  input.ClientIP,
		UserAgent:  input.UserAgent,
		EntityType: "user",
		EntityID:   func() string { if input.ActorID != nil { return input.ActorID.String() } ; return "" }(),
	})

	return nil
}
