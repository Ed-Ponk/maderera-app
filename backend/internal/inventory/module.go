package inventory

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"maderera/backend/internal/inventory/handlers"
	"maderera/backend/internal/inventory/repositories"
	"maderera/backend/internal/inventory/usecases"
	"maderera/backend/platform/clock"
	"maderera/backend/platform/config"
	"maderera/backend/platform/httpx/middleware"
)

type Module struct {
	Handler         *handlers.InventoryHandler
	Repo            usecases.InventoryRepository
	ImportOpeningUC *usecases.ImportOpeningUseCase
	Config          *config.Config
}

func New(pool *pgxpool.Pool, cfg *config.Config, clk clock.Clock) *Module {
	if clk == nil {
		clk = clock.NewRealClock()
	}
	repo := repositories.NewPGXInventoryRepository(pool)

	importOpeningUC := usecases.NewImportOpeningUseCase(repo, clk)
	ingressUC := usecases.NewRegisterIngressUseCase(repo, clk)
	exitUC := usecases.NewRegisterExitUseCase(repo, clk)
	adjustUC := usecases.NewRegisterAdjustmentUseCase(repo, clk)
	reversalUC := usecases.NewRegisterReversalUseCase(repo, clk)
	reconcileJob := usecases.NewReconciliationJob(repo)
	getStockUC := usecases.NewGetWarehouseStockUseCase(repo)
	getConsolidatedStockUC := usecases.NewGetConsolidatedStockUseCase(repo)
	getKardexUC := usecases.NewGetKardexUseCase(repo)
	listAdjustmentsUC := usecases.NewListAdjustmentsUseCase(repo)
	completeCostUC := usecases.NewCompleteMovementLineCostUseCase(repo, clk)
	getPendingCostsUC := usecases.NewGetPendingCostsUseCase(repo)
	getOpeningPendingCostsUC := usecases.NewGetOpeningPendingCostsUseCase(repo)
	getUnregularizedStockUC := usecases.NewGetUnregularizedStockUseCase(repo)
	dispatchTransferUC := usecases.NewDispatchTransferUseCase(repo, clk)
	receiveTransferUC := usecases.NewReceiveTransferUseCase(repo, clk)
	cancelTransferUC := usecases.NewCancelTransferUseCase(repo, clk)
	getTransferUC := usecases.NewGetTransferUseCase(repo)
	listTransfersUC := usecases.NewListTransfersUseCase(repo)
	cutUC := usecases.NewCutUseCase(repo, clk)

	handler := handlers.NewInventoryHandler(
		ingressUC,
		exitUC,
		adjustUC,
		reversalUC,
		reconcileJob,
		getStockUC,
		getConsolidatedStockUC,
		getKardexUC,
		listAdjustmentsUC,
		completeCostUC,
		getPendingCostsUC,
		getOpeningPendingCostsUC,
		getUnregularizedStockUC,
		dispatchTransferUC,
		receiveTransferUC,
		cancelTransferUC,
		getTransferUC,
		listTransfersUC,
		cutUC,
	)

	return &Module{
		Handler:         handler,
		Repo:            repo,
		ImportOpeningUC: importOpeningUC,
		Config:          cfg,
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW, pwdMW func(http.Handler) http.Handler) {
	// Permisos por rol para ingreso: Dueño, Administrativo, Encargado de Almacén.
	// Ventas queda explícitamente bloqueado para ingresos.
	canIngressMW := middleware.RequireRole("dueño", "administrativo", "encargado_almacen")

	// Permisos por rol para salida: Dueño, Administrativo, Ventas, Encargado de Almacén.
	canExitMW := middleware.RequireRole("dueño", "administrativo", "ventas", "encargado_almacen")

	// Permisos por rol para ajuste y reversión: Dueño, Administrativo, Encargado de Almacén.
	canAdjustAndReversalMW := middleware.RequireRole("dueño", "administrativo", "encargado_almacen")

	// Permisos para conciliación manual: Dueño, Administrativo
	canReconcileMW := middleware.RequireRole("dueño", "administrativo")

	r.Route("/api/v1/inventory", func(invRouter chi.Router) {
		invRouter.Use(authMW)
		invRouter.Use(pwdMW)

		// Consultas generales (Stock y Kardex) accesibles para los 4 roles (validadas por sede)
		invRouter.Get("/stock", m.Handler.GetStock)
		invRouter.Get("/stock/consolidated", m.Handler.GetConsolidatedStock)
		invRouter.Get("/kardex", m.Handler.GetKardex)

		// Registro de Ingreso
		invRouter.Group(func(ingressRouter chi.Router) {
			ingressRouter.Use(canIngressMW)
			ingressRouter.Post("/ingress", m.Handler.RegisterIngress)
		})

		// Registro de Salida
		invRouter.Group(func(exitRouter chi.Router) {
			exitRouter.Use(canExitMW)
			exitRouter.Post("/exit", m.Handler.RegisterExit)
		})

		// Registro y Consulta de Ajuste
		invRouter.Group(func(adjRouter chi.Router) {
			adjRouter.Use(canAdjustAndReversalMW)
			adjRouter.Post("/adjust", m.Handler.RegisterAdjustment)
			adjRouter.Get("/adjustments", m.Handler.ListAdjustments)
		})

		// Registro de Reversión
		invRouter.Group(func(revRouter chi.Router) {
			revRouter.Use(canAdjustAndReversalMW)
			revRouter.Post("/reversals", m.Handler.RegisterReversal)
		})

		// Ejecución de Conciliación
		invRouter.Group(func(recRouter chi.Router) {
			recRouter.Use(canReconcileMW)
			recRouter.Post("/reconciliation", m.Handler.RunReconciliation)
		})

		// Costos y partidas por regularizar (Dueño y Administrativo)
		invRouter.Group(func(costRouter chi.Router) {
			costRouter.Use(canReconcileMW)
			costRouter.Get("/pending-costs", m.Handler.GetPendingCosts)
			costRouter.Get("/openings/pending-costs", m.Handler.GetOpeningPendingCosts)
			costRouter.Post("/movement-lines/{line_id}/cost", m.Handler.CompleteMovementLineCost)
			costRouter.Get("/unregularized", m.Handler.GetUnregularizedStock)
		})

		// Registro de Cortes Atómicos (Dueño, Administrativo, Encargado de Almacén)
		invRouter.Group(func(cutRouter chi.Router) {
			canCutMW := middleware.RequireRole("dueño", "administrativo", "encargado_almacen")
			cutRouter.Use(canCutMW)
			cutRouter.Post("/cuts", m.Handler.RegisterCut)
			cutRouter.Post("/movements/cut", m.Handler.RegisterCut)
		})
	})

	// Transferencias entre Sedes
	r.Route("/api/v1/transfers", func(transRouter chi.Router) {
		transRouter.Use(authMW)
		transRouter.Use(pwdMW)

		// Consultas generales de transferencias
		transRouter.Get("/", m.Handler.ListTransfers)
		transRouter.Get("/{id}", m.Handler.GetTransfer)

		// Despacho de Transferencia (Dueño, Administrativo, Encargado)
		transRouter.Group(func(dispatchRouter chi.Router) {
			dispatchRouter.Use(middleware.RequireRole("dueño", "administrativo", "encargado_almacen"))
			dispatchRouter.Post("/", m.Handler.DispatchTransfer)
		})

		// Recepción de Transferencia (Dueño, Administrativo, Encargado, Ventas)
		transRouter.Group(func(receiveRouter chi.Router) {
			receiveRouter.Use(middleware.RequireRole("dueño", "administrativo", "encargado_almacen", "ventas"))
			receiveRouter.Post("/{id}/receive", m.Handler.ReceiveTransfer)
		})

		// Anulación de Transferencia (Dueño, Administrativo, Encargado)
		transRouter.Group(func(cancelRouter chi.Router) {
			cancelRouter.Use(middleware.RequireRole("dueño", "administrativo", "encargado_almacen"))
			cancelRouter.Post("/{id}/cancel", m.Handler.CancelTransfer)
		})
	})
}
