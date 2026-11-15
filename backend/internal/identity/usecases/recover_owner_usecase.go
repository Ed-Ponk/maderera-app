package usecases

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/google/uuid"

	auditDomain "maderera/backend/internal/audit/domain"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/auth"
	apperrors "maderera/backend/platform/errors"
)

var systemUUID = uuid.MustParse("00000000-0000-0000-0000-000000000000")

type RecoverOwnerUseCase struct {
	userRepo  repositories.UserRepository
	tokenRepo repositories.RefreshTokenRepository
	auditRepo auditRepos.AuditRepository
}

func NewRecoverOwnerUseCase(
	userRepo repositories.UserRepository,
	tokenRepo repositories.RefreshTokenRepository,
	auditRepo auditRepos.AuditRepository,
) *RecoverOwnerUseCase {
	return &RecoverOwnerUseCase{
		userRepo:  userRepo,
		tokenRepo: tokenRepo,
		auditRepo: auditRepo,
	}
}

func (uc *RecoverOwnerUseCase) Execute(ctx context.Context, email string) (string, error) {
	if email == "" {
		return "", errors.New("correo del dueño es obligatorio")
	}

	user, err := uc.userRepo.GetByEmail(ctx, email)
	if err != nil || user == nil {
		return "", apperrors.NewWithMessage(apperrors.CodeNotFound, "usuario no encontrado")
	}

	if user.RoleID != "dueño" {
		return "", apperrors.NewWithMessage(apperrors.CodePermissionDenied, "el usuario especificado no tiene rol de dueño")
	}

	tempPassword, err := generateAlphaNumeric(10)
	if err != nil {
		return "", fmt.Errorf("error generando clave temporal: %w", err)
	}

	hash, err := auth.HashPassword(tempPassword)
	if err != nil {
		return "", fmt.Errorf("error hasheando clave temporal: %w", err)
	}

	if err := uc.userRepo.UpdatePassword(ctx, user.ID, hash, true); err != nil {
		return "", fmt.Errorf("error actualizando contrasena temporal: %w", err)
	}

	if _, err := uc.userRepo.IncrementTokenVersion(ctx, user.ID); err != nil {
		return "", fmt.Errorf("error incrementando token_version: %w", err)
	}

	_ = uc.tokenRepo.RevokeAllForUser(ctx, user.ID)

	_ = uc.auditRepo.Insert(ctx, &auditDomain.AuditEntry{
		Action:     "auth.owner_recovered",
		ActorID:    &systemUUID,
		ActorRole:  "SYSTEM",
		EntityType: "user",
		EntityID:   user.ID.String(),
		NewData: map[string]interface{}{
			"email":                email,
			"must_change_password": true,
			"recovered_via":        "cli",
		},
	})

	return tempPassword, nil
}

func generateAlphaNumeric(n int) (string, error) {
	const charset = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789"
	result := make([]byte, n)
	for i := range result {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		result[i] = charset[num.Int64()]
	}
	return string(result), nil
}
