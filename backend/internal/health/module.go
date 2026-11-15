package health

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	healthhandlers "maderera/backend/internal/health/handlers"
	healthrepositories "maderera/backend/internal/health/repositories"
	healthusecases "maderera/backend/internal/health/usecases"
)

type Module struct {
	Handler *healthhandlers.HealthHandler
}

func New(pool *pgxpool.Pool) *Module {
	repo := healthrepositories.NewHealthRepository(pool)
	uc := healthusecases.NewCheckHealthUseCase(repo)
	handler := healthhandlers.NewHealthHandler(uc)
	return &Module{Handler: handler}
}

func (m *Module) RegisterRoutes(r chi.Router) {
	m.Handler.RegisterRoutes(r)
}
