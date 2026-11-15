package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	JWTIssuer = "maderera-api"
	FixedAlg  = "HS256"
)

type Claims struct {
	UserID       uuid.UUID `json:"sub"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	TokenVersion int       `json:"token_version"`
	jwt.RegisteredClaims
}

func GenerateAccessToken(userID uuid.UUID, email, role string, tokenVersion int, secret string, ttl time.Duration) (string, error) {
	if len(secret) < 32 {
		return "", errors.New("el secreto de JWT debe tener al menos 32 caracteres")
	}

	now := time.Now().UTC()
	claims := Claims{
		UserID:       userID,
		Email:        email,
		Role:         role,
		TokenVersion: tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    JWTIssuer,
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString([]byte(secret))
	if err != nil {
		return "", fmt.Errorf("error firmando token: %w", err)
	}

	return tokenStr, nil
}

func ValidateAccessToken(tokenStr, secret string) (*Claims, error) {
	if len(secret) < 32 {
		return nil, errors.New("el secreto de JWT es invalido o inseguro")
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{FixedAlg}),
		jwt.WithIssuer(JWTIssuer),
		jwt.WithExpirationRequired(),
	)

	token, err := parser.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		// Validacion explicita de que el metodo es exactamente HMAC y algoritmo HS256
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok || t.Method.Alg() != FixedAlg {
			return nil, fmt.Errorf("algoritmo no permitido: %v", t.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil {
		return nil, fmt.Errorf("token invalido: %w", err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("claims de token invalidos")
	}

	return claims, nil
}
