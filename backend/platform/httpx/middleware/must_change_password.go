package middleware

import (
	"net/http"
	"strings"

	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

// RequirePasswordChangeCleared bloquea cualquier accion si must_change_password es true,
// excepto POST /api/v1/auth/change-password y POST /api/v1/auth/logout (Adjustment 1).
func RequirePasswordChangeCleared() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := ActorFromContext(r.Context())
			if actor != nil && actor.MustChangePassword {
				path := r.URL.Path
				if r.Method == http.MethodPost && (strings.HasSuffix(path, "/auth/change-password") || strings.HasSuffix(path, "/auth/logout")) {
					next.ServeHTTP(w, r)
					return
				}

				response.Error(w, r, apperrors.New(apperrors.CodePasswordChangeRequired))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
