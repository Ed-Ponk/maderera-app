package catalog

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog/domain"
	"maderera/backend/internal/catalog/handlers"
	"maderera/backend/internal/catalog/repositories"
	"maderera/backend/internal/catalog/usecases"
	"maderera/backend/platform/config"
	"maderera/backend/platform/httpx/middleware"
)

type Module struct {
	Handler   *handlers.CatalogHandler
	Repo      repositories.CatalogRepository
	AuditRepo auditRepos.AuditRepository
	Config    *config.Config
}

func New(pool *pgxpool.Pool, cfg *config.Config) *Module {
	auditRepo := auditRepos.NewAuditRepository(pool)
	catalogRepo := repositories.NewCatalogRepository(pool, auditRepo)
	movementChecker := domain.NewNullMovementChecker()

	listVariantsUC := usecases.NewListVariantsUseCase(catalogRepo)
	getVariantByIDUC := usecases.NewGetVariantByIDUseCase(catalogRepo)
	createVariantUC := usecases.NewCreateVariantUseCase(catalogRepo, auditRepo)
	updateVariantUC := usecases.NewUpdateVariantUseCase(catalogRepo, movementChecker, auditRepo)
	deactivateVariantUC := usecases.NewDeactivateVariantUseCase(catalogRepo, movementChecker, auditRepo)
	activateVariantUC := usecases.NewActivateVariantUseCase(catalogRepo, auditRepo)
	setVariantPriceUC := usecases.NewSetVariantPriceUseCase(catalogRepo)
	updateAttrDefUC := usecases.NewUpdateAttributeDefinitionUseCase(catalogRepo, auditRepo)
	listProductsUC := usecases.NewListProductsUseCase(catalogRepo)
	createProductUC := usecases.NewCreateProductUseCase(catalogRepo, auditRepo)
	updateProductUC := usecases.NewUpdateProductUseCase(catalogRepo, auditRepo)
	deactivateProductUC := usecases.NewDeactivateProductUseCase(catalogRepo, auditRepo)
	activateProductUC := usecases.NewActivateProductUseCase(catalogRepo, auditRepo)
	deactivateTypeUC := usecases.NewDeactivateProductTypeUseCase(catalogRepo, auditRepo)

	handler := handlers.NewCatalogHandler(
		catalogRepo,
		listVariantsUC,
		getVariantByIDUC,
		createVariantUC,
		updateVariantUC,
		deactivateVariantUC,
		activateVariantUC,
		setVariantPriceUC,
		updateAttrDefUC,
		listProductsUC,
		createProductUC,
		updateProductUC,
		deactivateProductUC,
		activateProductUC,
		deactivateTypeUC,
		cfg.TrustedProxies,
	)

	return &Module{
		Handler:   handler,
		Repo:      catalogRepo,
		AuditRepo: auditRepo,
		Config:    cfg,
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW, pwdMW func(http.Handler) http.Handler) {
	ownerOnlyMW := middleware.RequireRole("dueño")
	ownerOrAdminMW := middleware.RequireRole("dueño", "administrativo")

	r.Route("/api/v1/catalog", func(catalogRouter chi.Router) {
		catalogRouter.Use(authMW)
		catalogRouter.Use(pwdMW)

		// Consultas generales accesibles para los 4 roles (dueño, administrativo, ventas, encargado_almacen)
		catalogRouter.Get("/types", m.Handler.ListProductTypes)
		catalogRouter.Get("/types/{id}/attributes", m.Handler.ListAttributeDefinitions)
		catalogRouter.Get("/products", m.Handler.ListProducts)
		catalogRouter.Get("/variants", m.Handler.ListVariants)
		catalogRouter.Get("/variants/{id}", m.Handler.GetVariantByID)

		// Rutas exclusivas del Dueño (gestión de tipos y atributos estructurales)
		catalogRouter.Group(func(ownerRouter chi.Router) {
			ownerRouter.Use(ownerOnlyMW)
			ownerRouter.Put("/types/{id}/attributes/{code}", m.Handler.UpdateAttributeDefinition)
			ownerRouter.Post("/types/{id}/deactivate", m.Handler.DeactivateProductType)
		})

		// Rutas para Dueño y Administrativo (productos, variantes y precios)
		catalogRouter.Group(func(adminRouter chi.Router) {
			adminRouter.Use(ownerOrAdminMW)

			// Productos
			adminRouter.Post("/products", m.Handler.CreateProduct)
			adminRouter.Patch("/products/{id}", m.Handler.UpdateProduct)
			adminRouter.Post("/products/{id}/deactivate", m.Handler.DeactivateProduct)
			adminRouter.Post("/products/{id}/activate", m.Handler.ActivateProduct)

			// Variantes
			adminRouter.Post("/variants", m.Handler.CreateVariant)
			adminRouter.Post("/products/{id}/variants", m.Handler.CreateVariant)
			adminRouter.Put("/variants/{id}", m.Handler.UpdateVariant)
			adminRouter.Post("/variants/{id}/deactivate", m.Handler.DeactivateVariant)
			adminRouter.Post("/variants/{id}/activate", m.Handler.ActivateVariant)

			// Precios
			adminRouter.Post("/variants/{id}/prices", m.Handler.SetVariantPrice)
		})
	})
}
