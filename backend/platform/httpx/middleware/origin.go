package middleware

import (
	"net/http"
	"net/url"
	"strings"

	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

// VerifyOrigin valida que la cabecera Origin (o Referer) coincida con los orígenes permitidos
// o con el propio host del servidor, previniendo ataques CSRF cross-origin (Adjustment 3).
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

			if origin != "" {
				if !isOriginAllowed(origin, allowedOrigins, r.Host) {
					response.Error(w, r, apperrors.New(apperrors.CodeInvalidOrigin))
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isOriginAllowed(origin string, allowed []string, host string) bool {
	parsedOrigin, err := url.Parse(origin)
	if err != nil {
		return false
	}

	// Coincide directamente con el host actual
	if strings.EqualFold(parsedOrigin.Host, host) {
		return true
	}

	// Coincide con la lista de origenes permitidos configurados
	cleanOrigin := strings.TrimRight(origin, "/")
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimRight(a, "/"), cleanOrigin) {
			return true
		}
	}

	return false
}
