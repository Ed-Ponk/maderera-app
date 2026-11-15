package identity_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"maderera/backend/internal/identity/domain"
	"maderera/backend/platform/auth"
	"maderera/backend/tests/integration/testhelper"
)

func TestAuth_RateLimiting_ProgressivePerEmailAndIP(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	targetEmail := "victima.bruteforce@madererasjt.pe"
	realPass := "ClaveReal2026!"
	hash, _ := auth.HashPassword(realPass)

	user := &domain.User{
		ID:                 uuid.New(),
		Email:              targetEmail,
		FullName:           "Usuario Objetivo",
		PasswordHash:       hash,
		RoleID:             "ventas",
		IsActive:           true,
		MustChangePassword: false,
		TokenVersion:       1,
	}
	_ = env.Identity.UserRepo.Create(env.Ctx, user)

	ipAttacker := "198.51.100.25"
	ipLegitimate := "203.0.113.10"

	// 1. El atacante desde IP A falla 7 veces consecutivas
	for i := 1; i <= 6; i++ {
		badBody, _ := json.Marshal(map[string]string{
			"email":    targetEmail,
			"password": "ClaveIncorrecta!",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ipAttacker)
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("intento %d debio ser 401, obtuvo %d", i, rec.Code)
		}
	}

	// 7mo intento del atacante -> Bloqueo duro con 429 Too Many Requests
	badBody7, _ := json.Marshal(map[string]string{
		"email":    targetEmail,
		"password": "ClaveIncorrecta!",
	})
	req7 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badBody7))
	req7.Header.Set("Content-Type", "application/json")
	req7.Header.Set("X-Forwarded-For", ipAttacker)
	rec7 := httptest.NewRecorder()
	env.Router.ServeHTTP(rec7, req7)

	if rec7.Code != http.StatusTooManyRequests {
		t.Fatalf("7mo intento debio ser bloqueado con 429, obtuvo %d: %s", rec7.Code, rec7.Body.String())
	}

	// 2. El usuario legítimo desde IP B intenta iniciar sesión inmediatamente -> ÉXITO (No está bloqueado)
	legitBody, _ := json.Marshal(map[string]string{
		"email":    targetEmail,
		"password": realPass,
	})
	reqLegit := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(legitBody))
	reqLegit.Header.Set("Content-Type", "application/json")
	reqLegit.Header.Set("X-Forwarded-For", ipLegitimate)
	recLegit := httptest.NewRecorder()
	env.Router.ServeHTTP(recLegit, reqLegit)

	if recLegit.Code != http.StatusOK {
		t.Fatalf("usuario legitimo desde IP B debio acceder con 200, pero obtuvo %d: %s", recLegit.Code, recLegit.Body.String())
	}
}
