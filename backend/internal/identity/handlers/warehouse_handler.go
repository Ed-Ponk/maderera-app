package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/internal/identity/repositories"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

type WarehouseHandler struct {
	warehouseRepo repositories.WarehouseRepository
}

func NewWarehouseHandler(warehouseRepo repositories.WarehouseRepository) *WarehouseHandler {
	return &WarehouseHandler{warehouseRepo: warehouseRepo}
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
