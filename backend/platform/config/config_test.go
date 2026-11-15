package config_test

import (
	"os"
	"testing"

	"maderera/backend/platform/config"
)

func TestConfig_AutoConstructDatabaseURLs(t *testing.T) {
	os.Clearenv()
	os.Setenv("DB_APP_PASSWORD", "secret_app_123")
	os.Setenv("DB_MIGRATOR_PASSWORD", "secret_mig_456")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("esperaba carga exitosa, obtuvo error: %v", err)
	}

	expectedAppURL := "postgres://maderera_app:secret_app_123@127.0.0.1:5432/maderera_db?sslmode=disable"
	if cfg.DatabaseURL != expectedAppURL {
		t.Errorf("esperaba DatabaseURL=%s, obtuvo=%s", expectedAppURL, cfg.DatabaseURL)
	}

	expectedMigURL := "postgres://maderera_migrator:secret_mig_456@127.0.0.1:5432/maderera_db?sslmode=disable"
	if cfg.DatabaseURLMigrator != expectedMigURL {
		t.Errorf("esperaba DatabaseURLMigrator=%s, obtuvo=%s", expectedMigURL, cfg.DatabaseURLMigrator)
	}

	if cfg.Address() != "127.0.0.1:8080" {
		t.Errorf("esperaba direccion 127.0.0.1:8080 por defecto, obtuvo=%s", cfg.Address())
	}
}

func TestConfig_RejectPasswordMismatch(t *testing.T) {
	os.Clearenv()
	os.Setenv("DB_APP_PASSWORD", "password_real")
	// URL con contraseña diferente
	os.Setenv("DATABASE_URL", "postgres://maderera_app:password_distinto@127.0.0.1:5432/maderera_db?sslmode=disable")

	_, err := config.Load()
	if err == nil {
		t.Fatal("esperaba fallo por discrepancia de contrasena, pero paso")
	}
}
