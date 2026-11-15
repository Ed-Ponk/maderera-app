package middleware

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

// RequireWarehouseScope garantiza que un usuario solo pueda operar o consultar recursos
// pertenecientes a las sedes asignadas en user_warehouses. El rol 'dueño' posee alcance global.
func RequireWarehouseScope(paramName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := ActorFromContext(r.Context())
			if actor == nil {
				response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
				return
			}

			if actor.Role == "dueño" {
				next.ServeHTTP(w, r)
				return
			}

			rawID := chi.URLParam(r, paramName)
			if rawID == "" {
				rawID = r.URL.Query().Get(paramName)
			}

			targetID, err := uuid.Parse(rawID)
			if err != nil {
				response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
				return
			}

			var hasAccess bool
			for _, wid := range actor.Warehouses {
				if wid == targetID {
					hasAccess = true
					break
				}
			}

			if !hasAccess {
				response.Error(w, r, apperrors.New(apperrors.CodeWarehouseOutOfScope))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
