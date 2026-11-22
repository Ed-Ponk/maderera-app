package imports

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/imports/handlers"
	"maderera/backend/internal/imports/repositories"
	"maderera/backend/internal/imports/usecases"
	"maderera/backend/platform/config"
	"maderera/backend/platform/httpx/middleware"
)

type Module struct {
	Handler    *handlers.ImportHandler
	BatchRepo  repositories.BatchRepository
	ValidateUC *usecases.ValidateImportUseCase
	ConfirmUC  *usecases.ConfirmImportUseCase
	Config     *config.Config
}

func New(
	pool *pgxpool.Pool,
	cfg *config.Config,
	catalogReader usecases.CatalogReader,
	invReader usecases.InventoryReader,
	openingExecutor usecases.InventoryOpeningExecutor,
	auditRepo auditRepos.AuditRepository,
) *Module {
	batchRepo := repositories.NewBatchRepository(pool)

	validateUC := usecases.NewValidateImportUseCase(batchRepo, catalogReader, invReader)
	confirmUC := usecases.NewConfirmImportUseCase(batchRepo, openingExecutor, nil, auditRepo)

	handler := handlers.NewImportHandler(batchRepo, validateUC, confirmUC)

	return &Module{
		Handler:    handler,
		BatchRepo:  batchRepo,
		ValidateUC: validateUC,
		ConfirmUC:  confirmUC,
		Config:     cfg,
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW, pwdMW func(http.Handler) http.Handler) {
	r.Route("/api/v1/imports", func(importRouter chi.Router) {
		importRouter.Use(authMW)
		importRouter.Use(pwdMW)

		// Solo Dueño y Administrativo tienen permiso de importar
		canImportMW := middleware.RequireRole("dueño", "administrativo")
		importRouter.Use(canImportMW)

		importRouter.Get("/template", m.Handler.DownloadTemplate)
		importRouter.Post("/batches", m.Handler.UploadBatch)
		importRouter.Get("/batches/{id}", m.Handler.GetBatch)
		importRouter.Post("/batches/{id}/confirm", m.Handler.ConfirmBatch)
	})
}
