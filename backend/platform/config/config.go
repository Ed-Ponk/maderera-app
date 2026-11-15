package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Environment          string
	HTTPPort             string
	DatabaseURL          string
	DatabaseURLMigrator  string
	JWTSecret            string
	TrustedProxies       []string
	InitialOwnerEmail    string
	InitialOwnerPassword string
}

func Load() (*Config, error) {
	cfg := &Config{
		Environment:          getEnv("ENVIRONMENT", "development"),
		HTTPPort:             getEnv("HTTP_PORT", "8080"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		DatabaseURLMigrator:  os.Getenv("DATABASE_URL_MIGRATOR"),
		JWTSecret:            os.Getenv("JWT_SECRET"),
		InitialOwnerEmail:    getEnv("INITIAL_OWNER_EMAIL", "dueno@madererasjt.pe"),
		InitialOwnerPassword: os.Getenv("INITIAL_OWNER_PASSWORD"),
	}

	trustedProxiesStr := getEnv("TRUSTED_PROXIES", "127.0.0.1/32,172.16.0.0/12")
	for _, proxy := range strings.Split(trustedProxiesStr, ",") {
		trimmed := strings.TrimSpace(proxy)
		if trimmed != "" {
			cfg.TrustedProxies = append(cfg.TrustedProxies, trimmed)
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return cfg, nil
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
