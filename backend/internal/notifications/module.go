package notifications

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/notifications/handlers"
	"maderera/backend/internal/notifications/repositories"
	"maderera/backend/internal/notifications/usecases"
	"maderera/backend/internal/notifications/worker"
	"maderera/backend/platform/config"
	"maderera/backend/platform/httpx/middleware"
)

type Module struct {
	Handler      *handlers.AlertHandler
	Repo         repositories.AlertRepository
	Worker       *worker.OutboxWorker
	ListAlertsUC *usecases.ListAlertsUseCase
	Config       *config.Config
}

func New(pool *pgxpool.Pool, cfg *config.Config) *Module {
	auditRepo := auditRepos.NewAuditRepository(pool)
	alertRepo := repositories.NewAlertRepository(pool)

	listAlertsUC := usecases.NewListAlertsUseCase(alertRepo)
	resolveAlertUC := usecases.NewResolveAlertUseCase(alertRepo, auditRepo)
	unreadCountUC := usecases.NewCountUnreadAlertsUseCase(alertRepo)
	processOutboxUC := usecases.NewProcessOutboxUseCase(alertRepo)

	outboxWorker := worker.NewOutboxWorker(processOutboxUC, 2*time.Second)

	handler := handlers.NewAlertHandler(
		listAlertsUC,
		resolveAlertUC,
		unreadCountUC,
	)

	return &Module{
		Handler:      handler,
		Repo:         alertRepo,
		Worker:       outboxWorker,
		ListAlertsUC: listAlertsUC,
		Config:       cfg,
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW, pwdMW func(http.Handler) http.Handler) {
	r.Route("/api/v1/notifications", func(notifRouter chi.Router) {
		notifRouter.Use(authMW)
		notifRouter.Use(pwdMW)

		// Solo Dueño y Administrativo tienen acceso a alertas
		canManageAlertsMW := middleware.RequireRole("dueño", "administrativo")
		notifRouter.Use(canManageAlertsMW)

		notifRouter.Get("/alerts", m.Handler.ListAlerts)
		notifRouter.Get("/alerts/unread-count", m.Handler.GetUnreadCount)
		notifRouter.Post("/alerts/{id}/resolve", m.Handler.ResolveAlert)
	})
}
