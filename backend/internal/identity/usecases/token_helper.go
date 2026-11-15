package usecases

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

func GenerateSecureToken(byteLength int) (rawToken string, tokenHash string, err error) {
	b := make([]byte, byteLength)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("error generando bytes aleatorios: %w", err)
	}
	rawToken = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(rawToken))
	tokenHash = hex.EncodeToString(h[:])
	return rawToken, tokenHash, nil
}

func HashTokenString(rawToken string) string {
	h := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(h[:])
}
