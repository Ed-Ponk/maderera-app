package config

import (
	"errors"
	"fmt"
	"net/url"
)

const (
	ExampleJWTSecret            = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	ExampleInitialOwnerPassword = "CambiarEnPrimerInicio2026!"
)

func (c *Config) Validate() error {
	var errs []error

	if c.HTTPPort == "" {
		errs = append(errs, errors.New("HTTP_PORT no puede estar vacio"))
	}

	// Validacion de JWT_SECRET
	if c.JWTSecret == "" {
		errs = append(errs, errors.New("JWT_SECRET no puede estar vacio"))
	} else if len(c.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET debe tener al menos 32 caracteres"))
	}

	// Validacion de consistencia entre DB_APP_PASSWORD y DATABASE_URL
	if c.DatabaseURL != "" && c.DBAppPassword != "" {
		if parsed, err := url.Parse(c.DatabaseURL); err == nil && parsed.User != nil {
			if pass, hasPass := parsed.User.Password(); hasPass && pass != c.DBAppPassword {
				errs = append(errs, fmt.Errorf("la contrasena en DATABASE_URL no coincide con DB_APP_PASSWORD; deje DATABASE_URL vacia para construirla automaticamente"))
			}
		}
	}

	// Validacion de consistencia entre DB_MIGRATOR_PASSWORD y DATABASE_URL_MIGRATOR
	if c.DatabaseURLMigrator != "" && c.DBMigratorPassword != "" {
		if parsed, err := url.Parse(c.DatabaseURLMigrator); err == nil && parsed.User != nil {
			if pass, hasPass := parsed.User.Password(); hasPass && pass != c.DBMigratorPassword {
				errs = append(errs, fmt.Errorf("la contrasena en DATABASE_URL_MIGRATOR no coincide con DB_MIGRATOR_PASSWORD; deje DATABASE_URL_MIGRATOR vacia para construirla automaticamente"))
			}
		}
	}

	if c.Environment == "production" {
		if c.DatabaseURL == "" {
			errs = append(errs, errors.New("DATABASE_URL es requerida en produccion"))
		}
		if c.JWTSecret == ExampleJWTSecret {
			errs = append(errs, errors.New("JWT_SECRET no puede ser el valor de ejemplo predeterminado en produccion"))
		}
		if c.InitialOwnerPassword == ExampleInitialOwnerPassword {
			errs = append(errs, errors.New("INITIAL_OWNER_PASSWORD no puede ser el valor de ejemplo predeterminado en produccion"))
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	return nil
}
