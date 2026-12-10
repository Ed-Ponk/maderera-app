package identity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/internal/identity/usecases"
	"maderera/backend/platform/auth"
	"maderera/backend/platform/db"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/tests/integration/testhelper"
)

type blockingEmailUserRepo struct {
	repositories.UserRepository
	loginRead chan struct{}
	release   chan struct{}
	pid       int
}

func (r *blockingEmailUserRepo) GetByEmailForUpdateWithTx(ctx context.Context, tx repositories.DBTX, email string) (*domain.User, error) {
	if err := tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&r.pid); err != nil {
		return nil, err
	}
	user, err := r.UserRepository.GetByEmailForUpdateWithTx(ctx, tx, email)
	close(r.loginRead)
	<-r.release
	return user, err
}

type failingWarehousesUserRepo struct {
	repositories.UserRepository
}

func (r *failingWarehousesUserRepo) GetUserWarehouses(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return nil, errors.New("fallo auxiliar de sedes")
}

func (r *failingWarehousesUserRepo) GetUserWarehousesWithTx(context.Context, repositories.DBTX, uuid.UUID) ([]uuid.UUID, error) {
	return nil, errors.New("fallo auxiliar de sedes")
}

func TestAuth_LoginRace_ChangePasswordRevokesSessionCreatedFromStalePassword(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	initialPass := "ClaveInicial2026!"
	newPass := "ClavePosterior2026!"
	initialHash, err := auth.HashPassword(initialPass)
	if err != nil {
		t.Fatalf("error hasheando clave inicial: %v", err)
	}

	userID := uuid.New()
	user := &domain.User{
		ID:                 userID,
		Email:              "carrera.login@madererasjt.pe",
		FullName:           "Usuario Carrera Login",
		PasswordHash:       initialHash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, user); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}

	uow := db.NewUnitOfWork(env.Pool)
	blockingRepo := &blockingEmailUserRepo{
		UserRepository: env.Identity.UserRepo,
		loginRead:      make(chan struct{}),
		release:        make(chan struct{}),
	}
	loginUC := usecases.NewLoginUseCase(
		uow,
		blockingRepo,
		env.Identity.RefreshTokenRepo,
		env.Identity.AuditRepo,
		env.Identity.RateLimiter,
		env.Config.JWTSecret,
	)
	changeUC := usecases.NewChangePasswordUseCase(
		uow,
		env.Identity.UserRepo,
		env.Identity.RefreshTokenRepo,
		env.Identity.AuditRepo,
		env.Config.JWTSecret,
	)

	var loginOut *usecases.LoginOutput
	var loginErr error
	var changeErr error
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		loginOut, loginErr = loginUC.Execute(env.Ctx, usecases.LoginInput{
			Email:     user.Email,
			Password:  initialPass,
			ClientIP:  "127.0.0.1",
			UserAgent: "login-race-test",
		})
	}()

	<-blockingRepo.loginRead

	changeStarted := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		close(changeStarted)
		_, changeErr = changeUC.Execute(env.Ctx, usecases.ChangePasswordInput{
			UserID:          userID,
			CurrentPassword: initialPass,
			NewPassword:     newPass,
			ClientIP:        "127.0.0.1",
			UserAgent:       "login-race-test",
		})
	}()

	<-changeStarted
	testhelper.WaitForBlocked(env.Ctx, t, env.Pool, blockingRepo.pid, 1)
	close(blockingRepo.release)
	wg.Wait()

	if loginErr != nil || loginOut == nil {
		t.Fatalf("login con la clave vigente al iniciar debio completarse: %v", loginErr)
	}
	if changeErr != nil {
		t.Fatalf("cambio de clave concurrente fallo: %v", changeErr)
	}

	persisted, err := env.Identity.UserRepo.GetByID(env.Ctx, userID)
	if err != nil || persisted == nil {
		t.Fatalf("error consultando usuario final: %v", err)
	}
	if persisted.TokenVersion != 2 {
		t.Fatalf("esperaba token_version=2 tras el cambio concurrente, obtuvo %d", persisted.TokenVersion)
	}
	if match, _ := auth.VerifyPassword(persisted.PasswordHash, newPass); !match {
		t.Fatalf("la clave final debio ser la nueva")
	}

	reqProtected := httptest.NewRequest(http.MethodGet, "/api/v1/warehouses/my-warehouses", nil)
	reqProtected.Header.Set("Authorization", "Bearer "+loginOut.AccessToken)
	recProtected := httptest.NewRecorder()
	env.Router.ServeHTTP(recProtected, reqProtected)
	if recProtected.Code != http.StatusUnauthorized {
		t.Fatalf("la sesion creada con clave obsoleta debio quedar invalidada, obtuvo %d: %s", recProtected.Code, recProtected.Body.String())
	}

	var refreshRevoked bool
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT is_revoked FROM refresh_tokens WHERE token_hash = $1",
		usecases.HashTokenString(loginOut.RawRefreshToken),
	).Scan(&refreshRevoked); err != nil {
		t.Fatalf("error consultando estado del refresh token generado en login: %v", err)
	}
	if !refreshRevoked {
		t.Fatalf("el refresh token generado con la clave obsoleta debio quedar revocado por el cambio concurrente")
	}

	refreshBody, _ := json.Marshal(map[string]string{"refresh_token": loginOut.RawRefreshToken})
	reqStaleRefresh := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", bytes.NewReader(refreshBody))
	reqStaleRefresh.Header.Set("Content-Type", "application/json")
	reqStaleRefresh.Header.Set("Origin", "http://localhost:4200")
	recStaleRefresh := httptest.NewRecorder()
	env.Router.ServeHTTP(recStaleRefresh, reqStaleRefresh)
	if recStaleRefresh.Code != http.StatusUnauthorized {
		t.Fatalf("el refresh token de la sesion previa al cambio debio ser rechazado con 401, obtuvo %d: %s", recStaleRefresh.Code, recStaleRefresh.Body.String())
	}
}

func TestAuth_RefreshToken_ReuseDetectedEvenWhenWarehouseLookupFails(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	userID := uuid.New()
	hash, err := auth.HashPassword("ClaveSegura2026!")
	if err != nil {
		t.Fatalf("error hasheando clave: %v", err)
	}
	if err := env.Identity.UserRepo.Create(env.Ctx, &domain.User{
		ID:                 userID,
		Email:              fmt.Sprintf("reuse.aux.%s@madererasjt.pe", userID.String()),
		FullName:           "Usuario Reutilizacion",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}); err != nil {
		t.Fatalf("error creando usuario: %v", err)
	}

	rawToken, tokenHash, err := usecases.GenerateSecureToken(32)
	if err != nil {
		t.Fatalf("error generando refresh token: %v", err)
	}
	familyID := uuid.New()
	if err := env.Identity.RefreshTokenRepo.Create(env.Ctx, &domain.RefreshToken{
		FamilyID:  familyID,
		UserID:    userID,
		TokenHash: tokenHash,
		IsUsed:    true,
		IsRevoked: false,
		ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour),
	}); err != nil {
		t.Fatalf("error creando refresh token: %v", err)
	}

	usedAt := time.Now().UTC().Add(-30 * time.Second)
	if _, err := env.Pool.Exec(env.Ctx,
		"UPDATE refresh_tokens SET is_used = true, used_at = $2 WHERE token_hash = $1",
		tokenHash, usedAt,
	); err != nil {
		t.Fatalf("error fijando used_at fuera de la ventana de gracia: %v", err)
	}

	var tokenID uuid.UUID
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT id FROM refresh_tokens WHERE token_hash = $1", tokenHash,
	).Scan(&tokenID); err != nil {
		t.Fatalf("error consultando id del token: %v", err)
	}

	uc := usecases.NewRefreshUseCase(
		env.Pool,
		env.Identity.RefreshTokenRepo,
		&failingWarehousesUserRepo{UserRepository: env.Identity.UserRepo},
		env.Identity.AuditRepo,
		env.Config.JWTSecret,
	)

	out, err := uc.Execute(env.Ctx, usecases.RefreshInput{
		RawRefreshToken: rawToken,
		ClientIP:        "127.0.0.1",
		UserAgent:       "reuse-aux-test",
		GracePeriod:     10 * time.Second,
	})
	if out != nil {
		t.Fatalf("la reutilizacion detectada no debio devolver sesion: %+v", out)
	}
	var domainErr *apperrors.DomainError
	if !errors.As(err, &domainErr) || domainErr.Code != apperrors.CodeTokenReused {
		t.Fatalf("esperaba error token_reused pese al fallo auxiliar, obtuvo %v", err)
	}

	var revokedCount int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM refresh_tokens WHERE family_id = $1 AND is_revoked = true",
		familyID,
	).Scan(&revokedCount); err != nil {
		t.Fatalf("error verificando revocacion de familia: %v", err)
	}
	if revokedCount != 1 {
		t.Fatalf("esperaba familia revocada pese al fallo auxiliar, obtuvo %d tokens revocados", revokedCount)
	}

	var alertCount int
	if err := env.Pool.QueryRow(env.Ctx,
		"SELECT COUNT(*) FROM audit_log WHERE action = 'auth.token_reused_alert' AND entity_id = $1",
		tokenID.String(),
	).Scan(&alertCount); err != nil {
		t.Fatalf("error verificando alerta de reutilizacion: %v", err)
	}
	if alertCount != 1 {
		t.Fatalf("esperaba una alerta HIGH de reutilizacion, obtuvo %d", alertCount)
	}
}
