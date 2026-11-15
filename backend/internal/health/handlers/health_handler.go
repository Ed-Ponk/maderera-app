package healthhandlers

import (
	"net/http"

	healthdomain "maderera/backend/internal/health/domain"
	"maderera/backend/internal/health/handlers/dto"
	healthusecases "maderera/backend/internal/health/usecases"
	"maderera/backend/platform/httpx/response"
)

type HealthHandler struct {
	checkHealthUC *healthusecases.CheckHealthUseCase
}

func NewHealthHandler(uc *healthusecases.CheckHealthUseCase) *HealthHandler {
	return &HealthHandler{checkHealthUC: uc}
}

func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	health := h.checkHealthUC.Execute(r.Context())
	res := dto.HealthResponse{
		Status:   string(health.Status),
		Database: string(health.Database),
	}

	statusCode := http.StatusOK
	if health.Status == healthdomain.StatusDegraded {
		statusCode = http.StatusServiceUnavailable
	}

	response.JSON(w, statusCode, res)
}
