package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"maderera/backend/internal/notifications/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

type AlertHandler struct {
	listAlertsUC   *usecases.ListAlertsUseCase
	resolveAlertUC *usecases.ResolveAlertUseCase
	unreadCountUC  *usecases.CountUnreadAlertsUseCase
}

func NewAlertHandler(
	listAlertsUC *usecases.ListAlertsUseCase,
	resolveAlertUC *usecases.ResolveAlertUseCase,
	unreadCountUC *usecases.CountUnreadAlertsUseCase,
) *AlertHandler {
	return &AlertHandler{
		listAlertsUC:   listAlertsUC,
		resolveAlertUC: resolveAlertUC,
		unreadCountUC:  unreadCountUC,
	}
}

func (h *AlertHandler) ListAlerts(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	var warehouseID *uuid.UUID
	if whParam := strings.TrimSpace(r.URL.Query().Get("warehouse_id")); whParam != "" {
		parsed, err := uuid.Parse(whParam)
		if err != nil {
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido"))
			return
		}
		warehouseID = &parsed
	}

	severity := strings.TrimSpace(r.URL.Query().Get("severity"))
	alertType := strings.TrimSpace(r.URL.Query().Get("alert_type"))
	unresolvedOnly := r.URL.Query().Get("unresolved_only") == "true" || r.URL.Query().Get("unresolved_only") == "1"

	limit := 50
	if limStr := strings.TrimSpace(r.URL.Query().Get("limit")); limStr != "" {
		if val, err := strconv.Atoi(limStr); err == nil && val > 0 {
			limit = val
		}
	}

	offset := 0
	if offStr := strings.TrimSpace(r.URL.Query().Get("offset")); offStr != "" {
		if val, err := strconv.Atoi(offStr); err == nil && val >= 0 {
			offset = val
		}
	}

	res, err := h.listAlertsUC.Execute(r.Context(), usecases.ListAlertsInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
		Severity:          severity,
		AlertType:         alertType,
		UnresolvedOnly:    unresolvedOnly,
		Limit:             limit,
		Offset:            offset,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]any{
		"alerts": res.Alerts,
		"total":  res.Total,
	})
}

func (h *AlertHandler) ResolveAlert(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	idParam := chi.URLParam(r, "id")
	alertID, err := uuid.Parse(idParam)
	if err != nil {
		response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "id de alerta inválido"))
		return
	}

	err = h.resolveAlertUC.Execute(r.Context(), usecases.ResolveAlertInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		AlertID:           alertID,
		IPAddress:         r.RemoteAddr,
		UserAgent:         r.UserAgent(),
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "Alerta resuelta exitosamente",
	})
}

func (h *AlertHandler) GetUnreadCount(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	var warehouseID *uuid.UUID
	if whParam := strings.TrimSpace(r.URL.Query().Get("warehouse_id")); whParam != "" {
		parsed, err := uuid.Parse(whParam)
		if err != nil {
			response.Error(w, r, apperrors.NewWithMessage(apperrors.CodeInvalidInput, "warehouse_id inválido"))
			return
		}
		warehouseID = &parsed
	}

	count, err := h.unreadCountUC.Execute(r.Context(), usecases.CountUnreadAlertsInput{
		ActorID:           actor.UserID,
		ActorRole:         actor.Role,
		ActorWarehouseIDs: actor.Warehouses,
		WarehouseID:       warehouseID,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]int{
		"unread_count": count,
	})
}
