package middleware

import (
	"fmt"
	"log/slog"
	"net/http"

	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					reqID, _ := r.Context().Value(RequestIDKey).(string)
					logger.Error("panico recuperado en peticion http",
						slog.String("request_id", reqID),
						slog.Any("panic", rec),
						slog.String("path", r.URL.Path),
					)
					err := apperrors.New(apperrors.CodeInternalError).WithCause(fmt.Errorf("%v", rec))
					response.Error(w, r, err)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
