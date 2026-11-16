package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"maderera/backend/platform/auth"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

const (
	ActorContextKey contextKey = "actor"
)

type SessionUser struct {
	ID                 uuid.UUID
	Email              string
	RoleID             string
	IsActive           bool
	MustChangePassword bool
	TokenVersion       int
}

type UserLookup interface {
	GetSessionUser(ctx context.Context, id uuid.UUID) (*SessionUser, error)
	GetUserWarehouses(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}

type Actor struct {
	UserID             uuid.UUID   `json:"user_id"`
	Email              string      `json:"email"`
	Role               string      `json:"role"`
	Warehouses         []uuid.UUID `json:"warehouses"`
	MustChangePassword bool        `json:"must_change_password"`
}

func ActorFromContext(ctx context.Context) *Actor {
	if a, ok := ctx.Value(ActorContextKey).(*Actor); ok {
		return a
	}
	return nil
}

func RequireAuth(jwtSecret string, userLookup UserLookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
				return
			}

			tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
			claims, err := auth.ValidateAccessToken(tokenStr, jwtSecret)
			if err != nil {
				response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
				return
			}

			if userLookup == nil {
				response.Error(w, r, apperrors.New(apperrors.CodeInternalError))
				return
			}

			// Verificacion en tiempo real contra base de datos (<0.2 ms)
			user, err := userLookup.GetSessionUser(r.Context(), claims.UserID)
			if err != nil || user == nil {
				response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
				return
			}

			// Revocacion inmediata: usuario inactivo
			if !user.IsActive {
				response.Error(w, r, apperrors.New(apperrors.CodeUserInactive))
				return
			}

			// Revocacion inmediata: incremento de token_version
			if user.TokenVersion != claims.TokenVersion {
				response.Error(w, r, apperrors.New(apperrors.CodeSessionRevoked))
				return
			}

			// Cargar sedes frescas asignadas
			warehouseIDs, _ := userLookup.GetUserWarehouses(r.Context(), user.ID)

			actor := &Actor{
				UserID:             user.ID,
				Email:              user.Email,
				Role:               user.RoleID,
				Warehouses:         warehouseIDs,
				MustChangePassword: user.MustChangePassword,
			}

			ctx := context.WithValue(r.Context(), ActorContextKey, actor)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole exige que el actor autenticado cuente con alguno de los roles autorizados.
// Si no cuenta con el rol, responde HTTP 403 (CodePermissionDenied).
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	roleSet := make(map[string]bool)
	for _, r := range allowedRoles {
		roleSet[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor := ActorFromContext(r.Context())
			if actor == nil {
				response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
				return
			}
			if !roleSet[actor.Role] {
				response.Error(w, r, apperrors.New(apperrors.CodePermissionDenied))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
