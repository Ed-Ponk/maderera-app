package identity

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/identity/handlers"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/internal/identity/usecases"
	"maderera/backend/platform/config"
	"maderera/backend/platform/db"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/ratelimit"
)

type Module struct {
	AuthHandler       *handlers.AuthHandler
	WarehouseHandler  *handlers.WarehouseHandler
	UserHandler       *handlers.UserHandler
	BootstrapOwnerUC  *usecases.BootstrapOwnerUseCase
	RecoverOwnerUC    *usecases.RecoverOwnerUseCase
	UpdateUserScopeUC *usecases.UpdateUserScopeUseCase
	RevokeSessionsUC  *usecases.RevokeSessionsUseCase
	ListUsersUC       *usecases.ListUsersUseCase
	CreateUserUC      *usecases.CreateUserUseCase
	UpdateUserUC      *usecases.UpdateUserUseCase
	ResetPasswordUC   *usecases.ResetPasswordUseCase
	DeactivateUserUC  *usecases.DeactivateUserUseCase
	ActivateUserUC    *usecases.ActivateUserUseCase
	ListWarehousesUC  *usecases.ListWarehousesUseCase
	CreateWarehouseUC *usecases.CreateWarehouseUseCase
	UpdateWarehouseUC *usecases.UpdateWarehouseUseCase
	UserRepo          repositories.UserRepository
	WarehouseRepo     repositories.WarehouseRepository
	RefreshTokenRepo  repositories.RefreshTokenRepository
	AuditRepo         auditRepos.AuditRepository
	RateLimiter       *ratelimit.MemoryRateLimiter
	Config            *config.Config
}

func New(pool *pgxpool.Pool, cfg *config.Config) *Module {
	userRepo := repositories.NewUserRepository(pool)
	warehouseRepo := repositories.NewWarehouseRepository(pool)
	tokenRepo := repositories.NewRefreshTokenRepository(pool)
	auditRepo := auditRepos.NewAuditRepository(pool)
	limiter := ratelimit.NewMemoryRateLimiter(5000, 0)

	uow := db.NewUnitOfWork(pool)
	loginUC := usecases.NewLoginUseCase(uow, userRepo, tokenRepo, auditRepo, limiter, cfg.JWTSecret)
	refreshUC := usecases.NewRefreshUseCase(pool, tokenRepo, userRepo, auditRepo, cfg.JWTSecret)
	logoutUC := usecases.NewLogoutUseCase(tokenRepo, auditRepo)
	changePasswordUC := usecases.NewChangePasswordUseCase(uow, userRepo, tokenRepo, auditRepo, cfg.JWTSecret)
	revokeSessionsUC := usecases.NewRevokeSessionsUseCase(userRepo, tokenRepo, auditRepo)
	bootstrapOwnerUC := usecases.NewBootstrapOwnerUseCase(userRepo, warehouseRepo, auditRepo)
	recoverOwnerUC := usecases.NewRecoverOwnerUseCase(userRepo, tokenRepo, auditRepo)
	updateUserScopeUC := usecases.NewUpdateUserScopeUseCase(userRepo, auditRepo)

	listUsersUC := usecases.NewListUsersUseCase(userRepo)
	createUserUC := usecases.NewCreateUserUseCase(userRepo, auditRepo)
	updateUserUC := usecases.NewUpdateUserUseCase(userRepo, auditRepo)
	resetPasswordUC := usecases.NewResetPasswordUseCase(userRepo, auditRepo)
	deactivateUserUC := usecases.NewDeactivateUserUseCase(userRepo, auditRepo)
	activateUserUC := usecases.NewActivateUserUseCase(userRepo, auditRepo)

	listWarehousesUC := usecases.NewListWarehousesUseCase(warehouseRepo, userRepo)
	createWarehouseUC := usecases.NewCreateWarehouseUseCase(warehouseRepo, auditRepo)
	updateWarehouseUC := usecases.NewUpdateWarehouseUseCase(warehouseRepo, auditRepo)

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

	warehouseHandler := handlers.NewWarehouseHandler(
		warehouseRepo,
		listWarehousesUC,
		createWarehouseUC,
		updateWarehouseUC,
	)

	userHandler := handlers.NewUserHandler(
		listUsersUC,
		createUserUC,
		updateUserUC,
		resetPasswordUC,
		deactivateUserUC,
		activateUserUC,
	)

	return &Module{
		AuthHandler:       authHandler,
		WarehouseHandler:  warehouseHandler,
		UserHandler:       userHandler,
		BootstrapOwnerUC:  bootstrapOwnerUC,
		RecoverOwnerUC:    recoverOwnerUC,
		UpdateUserScopeUC: updateUserScopeUC,
		RevokeSessionsUC:  revokeSessionsUC,
		ListUsersUC:       listUsersUC,
		CreateUserUC:      createUserUC,
		UpdateUserUC:      updateUserUC,
		ResetPasswordUC:   resetPasswordUC,
		DeactivateUserUC:  deactivateUserUC,
		ActivateUserUC:    activateUserUC,
		ListWarehousesUC:  listWarehousesUC,
		CreateWarehouseUC: createWarehouseUC,
		UpdateWarehouseUC: updateWarehouseUC,
		UserRepo:          userRepo,
		WarehouseRepo:     warehouseRepo,
		RefreshTokenRepo:  tokenRepo,
		AuditRepo:         auditRepo,
		RateLimiter:       limiter,
		Config:            cfg,
	}
}

func (m *Module) RegisterRoutes(r chi.Router) {
	authMW := middleware.RequireAuth(m.Config.JWTSecret, m.UserRepo)
	pwdMW := middleware.RequirePasswordChangeCleared()
	originMW := middleware.VerifyOrigin(m.Config.AllowedOrigins)
	ownerOnlyMW := middleware.RequireRole("dueño")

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

			// Gestión y consulta de sedes
			protected.Route("/warehouses", func(whRouter chi.Router) {
				whRouter.Get("/my-warehouses", m.WarehouseHandler.ListMyWarehouses)
				whRouter.With(middleware.RequireWarehouseScope("id")).Get("/{id}", m.WarehouseHandler.GetByID)

				// Rutas de administración exclusivas del Dueño
				whRouter.Group(func(ownerWh chi.Router) {
					ownerWh.Use(ownerOnlyMW)
					ownerWh.Get("/", m.WarehouseHandler.ListAll)
					ownerWh.Post("/", m.WarehouseHandler.Create)
					ownerWh.Patch("/{id}", m.WarehouseHandler.Update)
				})
			})

			// Administración de usuarios (exclusivo Dueño)
			protected.Route("/users", func(userRouter chi.Router) {
				userRouter.Use(ownerOnlyMW)
				userRouter.Get("/", m.UserHandler.List)
				userRouter.Post("/", m.UserHandler.Create)
				userRouter.Patch("/{id}", m.UserHandler.Update)
				userRouter.Post("/{id}/reset-password", m.UserHandler.ResetPassword)
				userRouter.Post("/{id}/deactivate", m.UserHandler.Deactivate)
				userRouter.Post("/{id}/activate", m.UserHandler.Activate)
			})
		})
	})
}
