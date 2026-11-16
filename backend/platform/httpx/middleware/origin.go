package middleware

import (
	"net/http"
	"net/url"
	"strings"

	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

// VerifyOrigin valida que la cabecera Origin (o Referer) coincida exactamente con
// los orígenes permitidos en la lista configurable ALLOWED_ORIGINS.
// Si el origen está ausente o no figura en la lista permitida, la petición se rechaza
// con CodeInvalidOrigin (403 Forbidden). No se admite coincidencia ciega por "mismo host".
func VerifyOrigin(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				// Si no hay Origin, verificar Referer si existe
				if ref := r.Header.Get("Referer"); ref != "" {
					if parsed, err := url.Parse(ref); err == nil {
						origin = parsed.Scheme + "://" + parsed.Host
					}
				}
			}

			// Origen ausente o no permitido -> Rechazar
			if origin == "" || !isOriginAllowed(origin, allowedOrigins) {
				response.Error(w, r, apperrors.New(apperrors.CodeInvalidOrigin))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isOriginAllowed(origin string, allowed []string) bool {
	cleanOrigin := strings.TrimRight(origin, "/")
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimRight(a, "/"), cleanOrigin) {
			return true
		}
	}
	return false
}
