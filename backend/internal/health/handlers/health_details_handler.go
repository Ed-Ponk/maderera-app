package healthhandlers

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

var startTime = time.Now()

type HealthDetailsHandler struct {
	pool *pgxpool.Pool
}

func NewHealthDetailsHandler(pool *pgxpool.Pool) *HealthDetailsHandler {
	return &HealthDetailsHandler{pool: pool}
}

type HealthDetailsResponse struct {
	Status        string          `json:"status"`
	Database      DatabaseDetails `json:"database"`
	UptimeSeconds int64           `json:"uptime_seconds"`
}

type DatabaseDetails struct {
	Status    string  `json:"status"`
	LatencyMs float64 `json:"latency_ms"`
}

func (h *HealthDetailsHandler) HealthDetails(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	// Exige rol explicito: Dueno o Administrativo (Adjustment 9)
	if actor.Role != "dueño" && actor.Role != "administrativo" {
		response.Error(w, r, apperrors.New(apperrors.CodePermissionDenied))
		return
	}

	ctx, cancel := r.Context(), func() {}
	defer cancel()

	start := time.Now()
	dbStatus := "connected"
	if err := h.pool.Ping(ctx); err != nil {
		dbStatus = "error"
	}
	latencyMs := float64(time.Since(start).Microseconds()) / 1000.0

	status := "ok"
	if dbStatus != "connected" {
		status = "degraded"
	}

	uptime := int64(time.Since(startTime).Seconds())

	response.JSON(w, http.StatusOK, HealthDetailsResponse{
		Status: status,
		Database: DatabaseDetails{
			Status:    dbStatus,
			LatencyMs: latencyMs,
		},
		UptimeSeconds: uptime,
	})
}
