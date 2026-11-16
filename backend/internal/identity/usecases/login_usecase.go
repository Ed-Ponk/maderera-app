package usecases

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/ratelimit"
)

type LoginInput struct {
	Email     string
	Password  string
	ClientIP  string
	UserAgent string
}

type LoginOutput struct {
	AccessToken        string
	RawRefreshToken    string
	User               *domain.User
	MustChangePassword bool
}

type LoginUseCase struct {
	userRepo    repositories.UserRepository
	tokenRepo   repositories.RefreshTokenRepository
	auditRepo   auditRepos.AuditRepository
	rateLimiter *ratelimit.MemoryRateLimiter
	jwtSecret   string
}

func NewLoginUseCase(
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo auditRepos.AuditRepository,
	rateLimiter *ratelimit.MemoryRateLimiter,
	jwtSecret string,
) *LoginUseCase {
	return &LoginUseCase{
		userRepo:    userRepo,
		tokenRepo:   tokenRepo,
		auditRepo:   auditRepo,
		rateLimiter: rateLimiter,
		jwtSecret:   jwtSecret,
	}
}

func (uc *LoginUseCase) Execute(ctx context.Context, input LoginInput) (*LoginOutput, error) {
	rateLimitKey := fmt.Sprintf("%s:%s", input.Email, input.ClientIP)

	if locked, _ := uc.rateLimiter.Check(rateLimitKey); locked {
		return nil, apperrors.New(apperrors.CodeTooManyRequests)
	}

	user, err := uc.userRepo.GetByEmail(ctx, input.Email)
	if err != nil {
		return nil, apperrors.New(apperrors.CodeInternalError)
	}

	var passwordHash *string
	if user != nil {
		passwordHash = &user.PasswordHash
	}

	// Verificacion de tiempo constante (dummy verify si el usuario no existe)
	matched, _ := auth.VerifyPasswordOrDummy(passwordHash, input.Password)

	if user == nil || !matched {
		uc.rateLimiter.RecordFailure(rateLimitKey)
		_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
			Action:     "auth.login_failed",
			ActorRole:  "anonymous",
			IPAddress:  input.ClientIP,
			UserAgent:  input.UserAgent,
			EntityType: "user",
			EntityID:   input.Email,
			NewData:    map[string]interface{}{"reason": "invalid_credentials"},
		})
		return nil, apperrors.New(apperrors.CodeUnauthenticated)
	}

	if !user.IsActive {
		uc.rateLimiter.RecordFailure(rateLimitKey)
		_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
			Action:     "auth.login_failed",
			ActorID:    &user.ID,
			ActorRole:  user.RoleID,
			IPAddress:  input.ClientIP,
			UserAgent:  input.UserAgent,
			EntityType: "user",
			EntityID:   user.ID.String(),
			NewData:    map[string]interface{}{"reason": "user_inactive"},
		})
		// Respuesta generica identica a credenciales incorrectas para evitar enumeracion de estado de cuenta
		return nil, apperrors.New(apperrors.CodeUnauthenticated)
	}

	uc.rateLimiter.RecordSuccess(rateLimitKey)

	accessToken, err := auth.GenerateAccessToken(
		user.ID,
		user.Email,
		user.RoleID,
		user.TokenVersion,
		uc.jwtSecret,
		15*time.Minute,
	)
	if err != nil {
		return nil, fmt.Errorf("error generando access token: %w", err)
	}

	rawRefreshToken, tokenHash, err := GenerateSecureToken(32)
	if err != nil {
		return nil, fmt.Errorf("error generando refresh token: %w", err)
	}

	familyID := uuid.New()
	expiresAt := time.Now().UTC().Add(7 * 24 * time.Hour)

	refreshToken := &domain.RefreshToken{
		FamilyID:  familyID,
		UserID:    user.ID,
		TokenHash: tokenHash,
		IsUsed:    false,
		IsRevoked: false,
		ExpiresAt: expiresAt,
	}

	if err := uc.tokenRepo.Create(ctx, refreshToken); err != nil {
		return nil, fmt.Errorf("error persistiendo refresh token: %w", err)
	}

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "auth.login_success",
		ActorID:    &user.ID,
		ActorRole:  user.RoleID,
		IPAddress:  input.ClientIP,
		UserAgent:  input.UserAgent,
		EntityType: "user",
		EntityID:   user.ID.String(),
	})

	return &LoginOutput{
		AccessToken:        accessToken,
		RawRefreshToken:    rawRefreshToken,
		User:               user,
		MustChangePassword: user.MustChangePassword,
	}, nil
}
