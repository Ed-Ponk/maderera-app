package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Environment          string
	HTTPHost             string
	HTTPPort             string
	DBHost               string
	DBPort               string
	DBName               string
	DBSSLMode            string
	DBMigratorUser       string
	DBMigratorPassword   string
	DBAppUser            string
	DBAppPassword        string
	DatabaseURL          string
	DatabaseURLMigrator  string
	JWTSecret            string
	CookieSecure         bool
	RefreshGracePeriod   time.Duration
	AllowedOrigins       []string
	TrustedProxies       []string
	InitialOwnerEmail    string
	InitialOwnerPassword string
	InitialOwnerName     string
}

func Load() (*Config, error) {
	env := getEnv("ENVIRONMENT", "development")
	defaultCookieSecure := env == "production"
	cookieSecure := defaultCookieSecure
	if val := os.Getenv("COOKIE_SECURE"); val != "" {
		if parsed, err := strconv.ParseBool(val); err == nil {
			cookieSecure = parsed
		}
	}

	gracePeriod := 10 * time.Second
	if val := os.Getenv("REFRESH_GRACE_PERIOD"); val != "" {
		if parsed, err := time.ParseDuration(val); err == nil {
			gracePeriod = parsed
		}
	}

	cfg := &Config{
		Environment:          env,
		HTTPHost:             getEnv("HTTP_HOST", "127.0.0.1"),
		HTTPPort:             getEnv("HTTP_PORT", "8080"),
		DBHost:               getEnv("DB_HOST", "127.0.0.1"),
		DBPort:               getEnv("DB_PORT", "5432"),
		DBName:               getEnv("DB_NAME", "maderera_db"),
		DBSSLMode:            getEnv("DB_SSLMODE", "disable"),
		DBMigratorUser:       getEnv("DB_MIGRATOR_USER", "maderera_migrator"),
		DBMigratorPassword:   os.Getenv("DB_MIGRATOR_PASSWORD"),
		DBAppUser:            getEnv("DB_APP_USER", "maderera_app"),
		DBAppPassword:        os.Getenv("DB_APP_PASSWORD"),
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		DatabaseURLMigrator:  os.Getenv("DATABASE_URL_MIGRATOR"),
		JWTSecret:            os.Getenv("JWT_SECRET"),
		CookieSecure:         cookieSecure,
		RefreshGracePeriod:   gracePeriod,
		InitialOwnerEmail:    getEnv("INITIAL_OWNER_EMAIL", "dueno@madererasjt.pe"),
		InitialOwnerPassword: os.Getenv("INITIAL_OWNER_PASSWORD"),
		InitialOwnerName:     os.Getenv("INITIAL_OWNER_NAME"),
	}

	originsStr := getEnv("ALLOWED_ORIGINS", "http://localhost:4200")
	for _, origin := range strings.Split(originsStr, ",") {
		trimmed := strings.TrimSpace(origin)
		if trimmed != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, trimmed)
		}
	}

	// Construcción automática de cadenas de conexión si no fueron provistas manualmente
	if cfg.DatabaseURL == "" && cfg.DBAppPassword != "" {
		cfg.DatabaseURL = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
			cfg.DBAppUser, cfg.DBAppPassword, cfg.DBHost, cfg.DBPort, cfg.DBName, cfg.DBSSLMode)
	}

	if cfg.DatabaseURLMigrator == "" && cfg.DBMigratorPassword != "" {
		cfg.DatabaseURLMigrator = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
			cfg.DBMigratorUser, cfg.DBMigratorPassword, cfg.DBHost, cfg.DBPort, cfg.DBName, cfg.DBSSLMode)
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

func (c *Config) Address() string {
	if c.HTTPHost == "" {
		return ":" + c.HTTPPort
	}
	return fmt.Sprintf("%s:%s", c.HTTPHost, c.HTTPPort)
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
