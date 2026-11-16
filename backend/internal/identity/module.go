package identity

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/handlers"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/internal/identity/usecases"
	"maderera/backend/platform/config"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/ratelimit"
)

type Module struct {
	AuthHandler      *handlers.AuthHandler
	WarehouseHandler *handlers.WarehouseHandler
	BootstrapOwnerUC  *usecases.BootstrapOwnerUseCase
	RecoverOwnerUC    *usecases.RecoverOwnerUseCase
	UpdateUserScopeUC *usecases.UpdateUserScopeUseCase
	RevokeSessionsUC  *usecases.RevokeSessionsUseCase
	UserRepo         repositories.UserRepository
	WarehouseRepo    repositories.WarehouseRepository
	RefreshTokenRepo repositories.RefreshTokenRepository
	AuditRepo        auditRepos.AuditRepository
	RateLimiter      *ratelimit.MemoryRateLimiter
	Config           *config.Config
}

func New(pool *pgxpool.Pool, cfg *config.Config) *Module {
	userRepo := repositories.NewUserRepository(pool)
	warehouseRepo := repositories.NewWarehouseRepository(pool)
	tokenRepo := repositories.NewRefreshTokenRepository(pool)
	auditRepo := auditRepos.NewAuditRepository(pool)
	limiter := ratelimit.NewMemoryRateLimiter(5000, 0)

	loginUC := usecases.NewLoginUseCase(userRepo, tokenRepo, auditRepo, limiter, cfg.JWTSecret)
	refreshUC := usecases.NewRefreshUseCase(pool, tokenRepo, userRepo, auditRepo, cfg.JWTSecret)
	logoutUC := usecases.NewLogoutUseCase(tokenRepo, auditRepo)
	changePasswordUC := usecases.NewChangePasswordUseCase(userRepo, tokenRepo, auditRepo)
	revokeSessionsUC := usecases.NewRevokeSessionsUseCase(userRepo, tokenRepo, auditRepo)
	bootstrapOwnerUC := usecases.NewBootstrapOwnerUseCase(userRepo, warehouseRepo, auditRepo)
	recoverOwnerUC := usecases.NewRecoverOwnerUseCase(userRepo, tokenRepo, auditRepo)
	updateUserScopeUC := usecases.NewUpdateUserScopeUseCase(userRepo, auditRepo)

	authHandler := handlers.NewAuthHandler(
		loginUC,
		refreshUC,
		logoutUC,
		changePasswordUC,
		revokeSessionsUC,
		cfg.TrustedProxies,
		cfg.CookieSecure,
		cfg.RefreshGracePeriod,
	)

	warehouseHandler := handlers.NewWarehouseHandler(warehouseRepo)

	return &Module{
		AuthHandler:      authHandler,
		WarehouseHandler: warehouseHandler,
		BootstrapOwnerUC:  bootstrapOwnerUC,
		RecoverOwnerUC:    recoverOwnerUC,
		UpdateUserScopeUC: updateUserScopeUC,
		RevokeSessionsUC:  revokeSessionsUC,
		UserRepo:         userRepo,
		WarehouseRepo:    warehouseRepo,
		RefreshTokenRepo: tokenRepo,
		AuditRepo:        auditRepo,
		RateLimiter:      limiter,
		Config:           cfg,
	}
}

func (m *Module) RegisterRoutes(r chi.Router) {
	authMW := middleware.RequireAuth(m.Config.JWTSecret, m.UserRepo)
	pwdMW := middleware.RequirePasswordChangeCleared()
	originMW := middleware.VerifyOrigin(m.Config.AllowedOrigins)

	r.Route("/api/v1", func(api chi.Router) {
		api.Route("/auth", func(authRouter chi.Router) {
			authRouter.Post("/login", m.AuthHandler.Login)
			authRouter.With(originMW).Post("/refresh", m.AuthHandler.Refresh)
			authRouter.With(originMW).Post("/logout", m.AuthHandler.Logout)

			authRouter.Group(func(authed chi.Router) {
				authed.Use(authMW)
				// /change-password está exenta del filtro must_change_password
				authed.Post("/change-password", m.AuthHandler.ChangePassword)
				authed.With(pwdMW).Post("/revoke-sessions", m.AuthHandler.RevokeSessions)
			})
		})

		api.Group(func(protected chi.Router) {
			protected.Use(authMW)
			protected.Use(pwdMW)

			protected.Route("/warehouses", func(whRouter chi.Router) {
				whRouter.With(middleware.RequireWarehouseScope("id")).Get("/{id}", m.WarehouseHandler.GetByID)
			})
		})
	})
}
