package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/internal/identity/repositories"
	"maderera/backend/internal/identity/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

type WarehouseHandler struct {
	warehouseRepo repositories.WarehouseRepository
	listUC        *usecases.ListWarehousesUseCase
	createUC      *usecases.CreateWarehouseUseCase
	updateUC      *usecases.UpdateWarehouseUseCase
}

func NewWarehouseHandler(
	warehouseRepo repositories.WarehouseRepository,
	listUC *usecases.ListWarehousesUseCase,
	createUC *usecases.CreateWarehouseUseCase,
	updateUC *usecases.UpdateWarehouseUseCase,
) *WarehouseHandler {
	return &WarehouseHandler{
		warehouseRepo: warehouseRepo,
		listUC:        listUC,
		createUC:      createUC,
		updateUC:      updateUC,
	}
}

type WarehouseResponse struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Address  string    `json:"address"`
	IsMain   bool      `json:"is_main"`
	IsActive bool      `json:"is_active"`
}

func (h *WarehouseHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	warehouseID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	wh, err := h.warehouseRepo.GetByID(r.Context(), warehouseID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInternalError))
		return
	}

	if wh == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeNotFound))
		return
	}

	response.JSON(w, http.StatusOK, WarehouseResponse{
		ID:       wh.ID,
		Code:     wh.Code,
		Name:     wh.Name,
		Address:  wh.Address,
		IsMain:   wh.IsMain,
		IsActive: wh.IsActive,
	})
}

// ListMyWarehouses retorna las sedes a las que tiene acceso el actor autenticado.
// Dueño recibe todas las sedes activas; otros roles solo las asignadas a su usuario.
func (h *WarehouseHandler) ListMyWarehouses(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	warehouses, err := h.listUC.ListMyWarehouses(r.Context(), actor.UserID, actor.Role)
	if err != nil {
		response.Error(w, r, err)
		return
	}

	var res []WarehouseResponse
	for _, wh := range warehouses {
		res = append(res, WarehouseResponse{
			ID:       wh.ID,
			Code:     wh.Code,
			Name:     wh.Name,
			Address:  wh.Address,
			IsMain:   wh.IsMain,
			IsActive: wh.IsActive,
		})
	}

	response.JSON(w, http.StatusOK, res)
}

// ListAll lista todas las sedes para administración (exclusivo Dueño).
func (h *WarehouseHandler) ListAll(w http.ResponseWriter, r *http.Request) {
	warehouses, err := h.listUC.ListAllWarehouses(r.Context())
	if err != nil {
		response.Error(w, r, err)
		return
	}

	var res []WarehouseResponse
	for _, wh := range warehouses {
		res = append(res, WarehouseResponse{
			ID:       wh.ID,
			Code:     wh.Code,
			Name:     wh.Name,
			Address:  wh.Address,
			IsMain:   wh.IsMain,
			IsActive: wh.IsActive,
		})
	}

	response.JSON(w, http.StatusOK, res)
}

type CreateWarehouseRequest struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Address string `json:"address"`
	IsMain  bool   `json:"is_main"`
}

func (h *WarehouseHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateWarehouseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	wh, err := h.createUC.Execute(r.Context(), usecases.CreateWarehouseInput{
		Code:      req.Code,
		Name:      req.Name,
		Address:   req.Address,
		IsMain:    req.IsMain,
		ActorID:   actor.UserID,
		ActorRole: actor.Role,
		ClientIP:  httpx.ExtractClientIP(r, nil),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusCreated, WarehouseResponse{
		ID:       wh.ID,
		Code:     wh.Code,
		Name:     wh.Name,
		Address:  wh.Address,
		IsMain:   wh.IsMain,
		IsActive: wh.IsActive,
	})
}

type UpdateWarehouseRequest struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	IsActive bool   `json:"is_active"`
}

func (h *WarehouseHandler) Update(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	warehouseID, err := uuid.Parse(rawID)
	if err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	var req UpdateWarehouseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	wh, err := h.updateUC.Execute(r.Context(), usecases.UpdateWarehouseInput{
		WarehouseID: warehouseID,
		Name:        req.Name,
		Address:     req.Address,
		IsActive:    req.IsActive,
		ActorID:     actor.UserID,
		ActorRole:   actor.Role,
		ClientIP:    httpx.ExtractClientIP(r, nil),
		UserAgent:   r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, WarehouseResponse{
		ID:       wh.ID,
		Code:     wh.Code,
		Name:     wh.Name,
		Address:  wh.Address,
		IsMain:   wh.IsMain,
		IsActive: wh.IsActive,
	})
}
