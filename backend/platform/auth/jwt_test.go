package auth_test

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"maderera/backend/platform/auth"
)

const testSecret = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef_valid"

func TestJWT_GenerateAndValidateClaims_WithTokenVersion(t *testing.T) {
	userID := uuid.New()
	email := "dueno@madererasjt.pe"
	role := "dueño"
	tokenVersion := 3

	tokenStr, err := auth.GenerateAccessToken(userID, email, role, tokenVersion, testSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("error generando token: %v", err)
	}

	claims, err := auth.ValidateAccessToken(tokenStr, testSecret)
	if err != nil {
		t.Fatalf("error validando token valido: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("esperaba UserID=%s, obtuvo=%s", userID, claims.UserID)
	}
	if claims.Email != email {
		t.Errorf("esperaba Email=%s, obtuvo=%s", email, claims.Email)
	}
	if claims.Role != role {
		t.Errorf("esperaba Role=%s, obtuvo=%s", role, claims.Role)
	}
	if claims.TokenVersion != tokenVersion {
		t.Errorf("esperaba TokenVersion=%d, obtuvo=%d", tokenVersion, claims.TokenVersion)
	}
	if claims.Issuer != auth.JWTIssuer {
		t.Errorf("esperaba Issuer=%s, obtuvo=%s", auth.JWTIssuer, claims.Issuer)
	}
}

func TestJWT_RejectNoneAlgorithm(t *testing.T) {
	userID := uuid.New()
	claims := auth.Claims{
		UserID:       userID,
		Email:        "attacker@test.com",
		Role:         "dueño",
		TokenVersion: 1,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    auth.JWTIssuer,
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(10 * time.Minute)),
		},
	}

	// Construir token forzado con algoritmo "none"
	unsignedToken := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	noneTokenStr, err := unsignedToken.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("error construyendo token none: %v", err)
	}

	_, err = auth.ValidateAccessToken(noneTokenStr, testSecret)
	if err == nil {
		t.Fatal("esperaba rechazo de algoritmo 'none', pero paso!")
	}
}

func TestJWT_RejectExpiredToken(t *testing.T) {
	userID := uuid.New()
	tokenStr, err := auth.GenerateAccessToken(userID, "test@test.com", "ventas", 1, testSecret, -1*time.Minute)
	if err != nil {
		t.Fatalf("error generando token: %v", err)
	}

	_, err = auth.ValidateAccessToken(tokenStr, testSecret)
	if err == nil {
		t.Fatal("esperaba rechazo de token expirado, pero paso!")
	}
}

func TestJWT_RejectWrongSecret(t *testing.T) {
	userID := uuid.New()
	tokenStr, err := auth.GenerateAccessToken(userID, "test@test.com", "ventas", 1, testSecret, 15*time.Minute)
	if err != nil {
		t.Fatalf("error generando token: %v", err)
	}

	wrongSecret := "another_different_secret_key_that_has_at_least_32_characters_123"
	_, err = auth.ValidateAccessToken(tokenStr, wrongSecret)
	if err == nil {
		t.Fatal("esperaba rechazo con secreto incorrecto, pero paso!")
	}
}
