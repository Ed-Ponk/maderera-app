package health

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	healthhandlers "maderera/backend/internal/health/handlers"
	healthrepositories "maderera/backend/internal/health/repositories"
	healthusecases "maderera/backend/internal/health/usecases"
)

type Module struct {
	Handler        *healthhandlers.HealthHandler
	DetailsHandler *healthhandlers.HealthDetailsHandler
}

func New(pool *pgxpool.Pool) *Module {
	repo := healthrepositories.NewHealthRepository(pool)
	uc := healthusecases.NewCheckHealthUseCase(repo)
	handler := healthhandlers.NewHealthHandler(uc)
	detailsHandler := healthhandlers.NewHealthDetailsHandler(pool)
	return &Module{
		Handler:        handler,
		DetailsHandler: detailsHandler,
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler, pwdMW func(http.Handler) http.Handler) {
	m.Handler.RegisterRoutes(r)

	if authMW != nil {
		r.Group(func(protected chi.Router) {
			protected.Use(authMW)
			if pwdMW != nil {
				protected.Use(pwdMW)
			}
			protected.Get("/api/v1/health/details", m.DetailsHandler.HealthDetails)
		})
	}
}
