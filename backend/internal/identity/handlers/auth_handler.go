package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/internal/identity/usecases"
	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/httpx/response"
)

type AuthHandler struct {
	loginUseCase          *usecases.LoginUseCase
	refreshUseCase        *usecases.RefreshUseCase
	logoutUseCase         *usecases.LogoutUseCase
	changePasswordUseCase *usecases.ChangePasswordUseCase
	revokeSessionsUseCase *usecases.RevokeSessionsUseCase
	trustedProxies        []string
	cookieSecure          bool
	gracePeriod           time.Duration
}

func NewAuthHandler(
	loginUseCase *usecases.LoginUseCase,
	refreshUseCase *usecases.RefreshUseCase,
	logoutUseCase *usecases.LogoutUseCase,
	changePasswordUseCase *usecases.ChangePasswordUseCase,
	revokeSessionsUseCase *usecases.RevokeSessionsUseCase,
	trustedProxies []string,
	cookieSecure bool,
	gracePeriod time.Duration,
) *AuthHandler {
	return &AuthHandler{
		loginUseCase:          loginUseCase,
		refreshUseCase:        refreshUseCase,
		logoutUseCase:         logoutUseCase,
		changePasswordUseCase: changePasswordUseCase,
		revokeSessionsUseCase: revokeSessionsUseCase,
		trustedProxies:        trustedProxies,
		cookieSecure:          cookieSecure,
		gracePeriod:           gracePeriod,
	}
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	AccessToken string      `json:"access_token"`
	User        UserPayload `json:"user"`
}

type UserPayload struct {
	ID                 uuid.UUID   `json:"id"`
	Email              string      `json:"email"`
	FullName           string      `json:"full_name"`
	Role               string      `json:"role"`
	MustChangePassword bool        `json:"must_change_password"`
	Warehouses         []uuid.UUID `json:"warehouses"`
}

func userToPayload(user *domain.User, warehouses []uuid.UUID, mustChange bool) UserPayload {
	if warehouses == nil {
		warehouses = []uuid.UUID{}
	}
	return UserPayload{
		ID:                 user.ID,
		Email:              user.Email,
		FullName:           user.FullName,
		Role:               user.RoleID,
		MustChangePassword: mustChange,
		Warehouses:         warehouses,
	}
}

func (h *AuthHandler) setRefreshCookie(w http.ResponseWriter, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    rawToken,
		Path:     "/api/v1/auth",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   7 * 24 * 3600,
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	clientIP := httpx.ExtractClientIP(r, h.trustedProxies)
	userAgent := r.UserAgent()

	out, err := h.loginUseCase.Execute(r.Context(), usecases.LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		ClientIP:  clientIP,
		UserAgent: userAgent,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	h.setRefreshCookie(w, out.RawRefreshToken)

	response.JSON(w, http.StatusOK, LoginResponse{
		AccessToken: out.AccessToken,
		User:        userToPayload(out.User, out.Warehouses, out.MustChangePassword),
	})
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token,omitempty"`
}

type RefreshResponse struct {
	AccessToken string      `json:"access_token"`
	User        UserPayload `json:"user"`
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var rawToken string

	// Primero intentar leer de la cookie httpOnly
	if cookie, err := r.Cookie("refresh_token"); err == nil && cookie.Value != "" {
		rawToken = cookie.Value
	}

	// Si no vino en cookie, intentar leer del body JSON (para clientes de consola o pruebas)
	if rawToken == "" && r.Body != nil {
		var req RefreshRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		rawToken = req.RefreshToken
	}

	if rawToken == "" {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	clientIP := httpx.ExtractClientIP(r, h.trustedProxies)
	userAgent := r.UserAgent()

	out, err := h.refreshUseCase.Execute(r.Context(), usecases.RefreshInput{
		RawRefreshToken: rawToken,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
		GracePeriod:     h.gracePeriod,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	if out.User == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInternalError))
		return
	}

	// Establecer nueva cookie rotada
	h.setRefreshCookie(w, out.RawRefreshToken)

	response.JSON(w, http.StatusOK, RefreshResponse{
		AccessToken: out.AccessToken,
		User:        userToPayload(out.User, out.Warehouses, out.User.MustChangePassword),
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var rawToken string
	if cookie, err := r.Cookie("refresh_token"); err == nil {
		rawToken = cookie.Value
	}

	var actorID *uuid.UUID
	var actorRole string
	actor := middleware.ActorFromContext(r.Context())
	if actor != nil {
		actorID = &actor.UserID
		actorRole = actor.Role
	}

	clientIP := httpx.ExtractClientIP(r, h.trustedProxies)
	userAgent := r.UserAgent()

	_ = h.logoutUseCase.Execute(r.Context(), usecases.LogoutInput{
		RawRefreshToken: rawToken,
		ActorID:         actorID,
		ActorRole:       actorRole,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
	})

	// Limpiar cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/api/v1/auth",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})

	response.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, r, apperrors.New(apperrors.CodeInvalidInput))
		return
	}

	clientIP := httpx.ExtractClientIP(r, h.trustedProxies)
	userAgent := r.UserAgent()

	out, err := h.changePasswordUseCase.Execute(r.Context(), usecases.ChangePasswordInput{
		UserID:          actor.UserID,
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
		ClientIP:        clientIP,
		UserAgent:       userAgent,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	h.setRefreshCookie(w, out.RawRefreshToken)

	response.JSON(w, http.StatusOK, LoginResponse{
		AccessToken: out.AccessToken,
		User:        userToPayload(out.User, out.Warehouses, out.MustChangePassword),
	})
}

func (h *AuthHandler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	actor := middleware.ActorFromContext(r.Context())
	if actor == nil {
		response.Error(w, r, apperrors.New(apperrors.CodeUnauthenticated))
		return
	}

	clientIP := httpx.ExtractClientIP(r, h.trustedProxies)
	userAgent := r.UserAgent()

	err := h.revokeSessionsUseCase.Execute(r.Context(), usecases.RevokeSessionsInput{
		TargetUserID: actor.UserID,
		ActorID:      actor.UserID,
		ActorRole:    actor.Role,
		ClientIP:     clientIP,
		UserAgent:    userAgent,
	})
	if err != nil {
		response.Error(w, r, err)
		return
	}

	// Limpiar cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/api/v1/auth",
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})

	response.JSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "Todas las sesiones han sido revocadas exitosamente.",
	})
}
