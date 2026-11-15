package healthhandlers

import "github.com/go-chi/chi/v5"

func (h *HealthHandler) RegisterRoutes(r chi.Router) {
	r.Get("/api/v1/health", h.Check)
}
