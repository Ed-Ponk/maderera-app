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
	"maderera/backend/platform/db"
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
	Warehouses         []uuid.UUID
	MustChangePassword bool
}

type LoginUseCase struct {
	uow         db.UnitOfWork
	userRepo    repositories.UserRepository
	tokenRepo   repositories.RefreshTokenRepository
	auditRepo   auditRepos.AuditRepository
	rateLimiter *ratelimit.MemoryRateLimiter
	jwtSecret   string
}

func NewLoginUseCase(
	uow db.UnitOfWork,
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo auditRepos.AuditRepository,
	rateLimiter *ratelimit.MemoryRateLimiter,
	jwtSecret string,
) *LoginUseCase {
	return &LoginUseCase{
		uow:         uow,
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

	var result *LoginOutput
	var failureReason string
	var failedUserID *uuid.UUID
	failedRole := "anonymous"
	failedEntityID := ""

	err := uc.uow.WithinTx(ctx, func(ctx context.Context, tx db.Tx) error {
		user, err := uc.userRepo.GetByEmailForUpdateWithTx(ctx, tx, input.Email)
		if err != nil {
			return apperrors.New(apperrors.CodeInternalError)
		}

		var passwordHash *string
		if user != nil {
			passwordHash = &user.PasswordHash
		}

		matched, _ := auth.VerifyPasswordOrDummy(passwordHash, input.Password)
		if user == nil || !matched {
			failureReason = "invalid_credentials"
			failedEntityID = input.Email
			if user != nil {
				failedUserID = &user.ID
				failedRole = user.RoleID
			}
			return apperrors.New(apperrors.CodeUnauthenticated)
		}

		if !user.IsActive {
			failureReason = "user_inactive"
			failedUserID = &user.ID
			failedRole = user.RoleID
			failedEntityID = user.ID.String()
			return apperrors.New(apperrors.CodeUnauthenticated)
		}

		accessToken, err := auth.GenerateAccessToken(
			user.ID,
			user.Email,
			user.RoleID,
			user.TokenVersion,
			uc.jwtSecret,
			15*time.Minute,
		)
		if err != nil {
			return fmt.Errorf("error generando access token: %w", err)
		}

		rawRefreshToken, tokenHash, err := GenerateSecureToken(32)
		if err != nil {
			return fmt.Errorf("error generando refresh token: %w", err)
		}

		refreshToken := &domain.RefreshToken{
			FamilyID:  uuid.New(),
			UserID:    user.ID,
			TokenHash: tokenHash,
			IsUsed:    false,
			IsRevoked: false,
			ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
		}
		if err := uc.tokenRepo.CreateWithTx(ctx, tx, refreshToken); err != nil {
			return fmt.Errorf("error persistiendo refresh token: %w", err)
		}

		warehouses, err := uc.userRepo.GetUserWarehousesWithTx(ctx, tx, user.ID)
		if err != nil {
			return fmt.Errorf("error obteniendo sedes del usuario: %w", err)
		}

		if err := uc.auditRepo.InsertTx(ctx, tx, &auditDomain.AuditEntry{
			Action:     "auth.login_success",
			ActorID:    &user.ID,
			ActorRole:  user.RoleID,
			IPAddress:  input.ClientIP,
			UserAgent:  input.UserAgent,
			EntityType: "user",
			EntityID:   user.ID.String(),
		}); err != nil {
			return fmt.Errorf("error registrando login exitoso: %w", err)
		}

		result = &LoginOutput{
			AccessToken:        accessToken,
			RawRefreshToken:    rawRefreshToken,
			User:               user,
			Warehouses:         warehouses,
			MustChangePassword: user.MustChangePassword,
		}
		return nil
	})
	if err != nil {
		if failureReason != "" {
			uc.rateLimiter.RecordFailure(rateLimitKey)
			_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
				Action:     "auth.login_failed",
				ActorID:    failedUserID,
				ActorRole:  failedRole,
				IPAddress:  input.ClientIP,
				UserAgent:  input.UserAgent,
				EntityType: "user",
				EntityID:   failedEntityID,
				NewData:    map[string]interface{}{"reason": failureReason},
			})
		}
		return nil, err
	}

	uc.rateLimiter.RecordSuccess(rateLimitKey)
	return result, nil
}
