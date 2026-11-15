package config_test

import (
	"os"
	"testing"

	"maderera/backend/platform/config"
)

const validSecret = "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"

func TestConfig_AutoConstructDatabaseURLs(t *testing.T) {
	os.Clearenv()
	os.Setenv("JWT_SECRET", validSecret)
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
	os.Setenv("JWT_SECRET", validSecret)
	os.Setenv("DB_APP_PASSWORD", "password_real")
	// URL con contraseña diferente
	os.Setenv("DATABASE_URL", "postgres://maderera_app:password_distinto@127.0.0.1:5432/maderera_db?sslmode=disable")

	_, err := config.Load()
	if err == nil {
		t.Fatal("esperaba fallo por discrepancia de contrasena, pero paso")
	}
}

func TestConfig_JWTSecret_Validation(t *testing.T) {
	tests := []struct {
		name      string
		secret    string
		expectErr bool
	}{
		{
			name:      "secreto vacio debe fallar",
			secret:    "",
			expectErr: true,
		},
		{
			name:      "secreto corto menor a 32 caracteres debe fallar",
			secret:    "clave_corta_123",
			expectErr: true,
		},
		{
			name:      "secreto igual al ejemplo predeterminado debe fallar",
			secret:    config.ExampleJWTSecret,
			expectErr: true,
		},
		{
			name:      "secreto valido de 64 caracteres debe pasar",
			secret:    validSecret,
			expectErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			os.Clearenv()
			os.Setenv("JWT_SECRET", tc.secret)
			os.Setenv("DB_APP_PASSWORD", "pass123")
			os.Setenv("DB_MIGRATOR_PASSWORD", "pass456")

			_, err := config.Load()
			if tc.expectErr && err == nil {
				t.Fatalf("esperaba error para secreto '%s', pero paso", tc.secret)
			}
			if !tc.expectErr && err != nil {
				t.Fatalf("esperaba exito para secreto '%s', pero fallo: %v", tc.secret, err)
			}
		})
	}
}
