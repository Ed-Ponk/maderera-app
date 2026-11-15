package health

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	healthhandlers "maderera/backend/internal/health/handlers"
	healthrepositories "maderera/backend/internal/health/repositories"
	healthusecases "maderera/backend/internal/health/usecases"
	"maderera/backend/internal/identity/repositories"
	"maderera/backend/platform/httpx/middleware"
)

type Module struct {
	Handler        *healthhandlers.HealthHandler
	DetailsHandler *healthhandlers.HealthDetailsHandler
	userRepo       repositories.UserRepository
	jwtSecret      string
}

func New(pool *pgxpool.Pool, userRepo repositories.UserRepository, jwtSecret string) *Module {
	repo := healthrepositories.NewHealthRepository(pool)
	uc := healthusecases.NewCheckHealthUseCase(repo)
	handler := healthhandlers.NewHealthHandler(uc)
	detailsHandler := healthhandlers.NewHealthDetailsHandler(pool)
	return &Module{
		Handler:        handler,
		DetailsHandler: detailsHandler,
		userRepo:       userRepo,
		jwtSecret:      jwtSecret,
	}
}

func (m *Module) RegisterRoutes(r chi.Router) {
	m.Handler.RegisterRoutes(r)

	if m.userRepo != nil && m.jwtSecret != "" {
		authMW := middleware.RequireAuth(m.jwtSecret, m.userRepo)
		r.With(authMW).Get("/api/v1/health/details", m.DetailsHandler.HealthDetails)
	}
}
