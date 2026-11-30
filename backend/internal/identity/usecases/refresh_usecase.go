package usecases

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
	apperrors "maderera/backend/platform/errors"
)

type RefreshInput struct {
	RawRefreshToken string
	ClientIP        string
	UserAgent       string
	GracePeriod     time.Duration
}

type RefreshOutput struct {
	AccessToken     string
	RawRefreshToken string
	User            *domain.User
	Warehouses      []uuid.UUID
}

type RefreshUseCase struct {
	pool      *pgxpool.Pool
	tokenRepo repositories.RefreshTokenRepository
	userRepo  repositories.UserRepository
	auditRepo auditRepos.AuditRepository
	jwtSecret string
}

func NewRefreshUseCase(
	pool *pgxpool.Pool,
	tokenRepo repositories.RefreshTokenRepository,
	userRepo repositories.UserRepository,
	auditRepo auditRepos.AuditRepository,
	jwtSecret string,
) *RefreshUseCase {
	return &RefreshUseCase{
		pool:      pool,
		tokenRepo: tokenRepo,
		userRepo:  userRepo,
		auditRepo: auditRepo,
		jwtSecret: jwtSecret,
	}
}

func (uc *RefreshUseCase) Execute(ctx context.Context, input RefreshInput) (*RefreshOutput, error) {
	if input.RawRefreshToken == "" {
		return nil, apperrors.New(apperrors.CodeUnauthenticated)
	}

	tokenHash := HashTokenString(input.RawRefreshToken)
	now := time.Now().UTC()

	tx, err := uc.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("error al iniciar transaccion para refresh: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. Bloqueo pesimista FOR UPDATE sobre la fila del token
	token, err := uc.tokenRepo.GetByHashForUpdate(ctx, tx, tokenHash)
	if err != nil {
		return nil, apperrors.New(apperrors.CodeInternalError)
	}

	if token == nil || token.IsRevoked || now.After(token.ExpiresAt) {
		return nil, apperrors.New(apperrors.CodeUnauthenticated)
	}

	user, err := uc.userRepo.GetByID(ctx, token.UserID)
	if err != nil || user == nil || !user.IsActive {
		_ = uc.tokenRepo.RevokeFamilyWithTx(ctx, tx, token.FamilyID)
		_ = tx.Commit(ctx)
		return nil, apperrors.New(apperrors.CodeUserInactive)
	}

	// 2. Deteccion de reintentos vs. ataque de reutilizacion (Adjustment 2)
	if token.IsUsed {
		// Validar si estamos dentro de la ventana de gracia para reintentos por red inestable
		if token.UsedAt != nil && now.Sub(*token.UsedAt) <= input.GracePeriod {
			warehouses, err := uc.userRepo.GetUserWarehousesWithTx(ctx, tx, user.ID)
			if err != nil {
				return nil, fmt.Errorf("error obteniendo sedes del usuario: %w", err)
			}

			// Reintento legitimo dentro de la ventana: devolver token hijo activo
			latestChild, err := uc.tokenRepo.GetLatestActiveChildInFamily(ctx, tx, token.FamilyID)
			if err != nil || latestChild == nil {
				return nil, apperrors.New(apperrors.CodeUnauthenticated)
			}

			newAccessToken, err := auth.GenerateAccessToken(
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

			if err := tx.Commit(ctx); err != nil {
				return nil, fmt.Errorf("error confirmando transaccion: %w", err)
			}

			return &RefreshOutput{
				AccessToken:     newAccessToken,
				RawRefreshToken: input.RawRefreshToken,
				User:            user,
				Warehouses:      warehouses,
			}, nil
		}

		// Reutilizacion fuera de la ventana de gracia: Ataque o robo de token detectado
		_ = uc.tokenRepo.RevokeFamilyWithTx(ctx, tx, token.FamilyID)
		_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
			Action:     "auth.token_reused_alert",
			ActorID:    &token.UserID,
			ActorRole:  user.RoleID,
			IPAddress:  input.ClientIP,
			UserAgent:  input.UserAgent,
			EntityType: "refresh_token",
			EntityID:   token.ID.String(),
			NewData: map[string]interface{}{
				"family_id": token.FamilyID.String(),
				"severity":  "HIGH",
				"alert":     "intento de reutilizacion de refresh token fuera de la ventana de gracia",
			},
		})
		_ = tx.Commit(ctx)

		return nil, apperrors.New(apperrors.CodeTokenReused)
	}

	// 3. Rotacion normal: marcar usado y crear nuevo token hijo en la misma familia
	if err := uc.tokenRepo.MarkUsedWithTx(ctx, tx, token.ID, now); err != nil {
		return nil, fmt.Errorf("error marcando token usado: %w", err)
	}

	newRawToken, newTokenHash, err := GenerateSecureToken(32)
	if err != nil {
		return nil, fmt.Errorf("error generando nuevo token: %w", err)
	}

	newRefreshToken := &domain.RefreshToken{
		FamilyID:  token.FamilyID,
		UserID:    user.ID,
		TokenHash: newTokenHash,
		IsUsed:    false,
		IsRevoked: false,
		ExpiresAt: now.Add(7 * 24 * time.Hour),
	}

	if err := uc.tokenRepo.CreateWithTx(ctx, tx, newRefreshToken); err != nil {
		return nil, fmt.Errorf("error persistiendo nuevo refresh token: %w", err)
	}

	warehouses, err := uc.userRepo.GetUserWarehousesWithTx(ctx, tx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo sedes del usuario: %w", err)
	}

	newAccessToken, err := auth.GenerateAccessToken(
		user.ID,
		user.Email,
		user.RoleID,
		user.TokenVersion,
		uc.jwtSecret,
		15*time.Minute,
	)
	if err != nil {
		return nil, fmt.Errorf("error generando nuevo access token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("error confirmando rotacion de tokens: %w", err)
	}

	return &RefreshOutput{
		AccessToken:     newAccessToken,
		RawRefreshToken: newRawToken,
		User:            user,
		Warehouses:      warehouses,
	}, nil
}
