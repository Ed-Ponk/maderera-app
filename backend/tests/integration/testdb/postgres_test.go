package testdb

import (
	"strings"
	"testing"
	"time"
)

func TestResolveStartupTimeout(t *testing.T) {
	t.Run("por defecto 90s si la variable no esta definida", func(t *testing.T) {
		t.Setenv(startupTimeoutEnvVar, "")
		d, err := resolveStartupTimeout()
		if err != nil {
			t.Fatalf("no se esperaba error: %v", err)
		}
		if d != 90*time.Second {
			t.Fatalf("esperaba 90s por defecto, obtuvo %s", d)
		}
	})

	t.Run("respeta duracion valida configurada", func(t *testing.T) {
		t.Setenv(startupTimeoutEnvVar, "2m")
		d, err := resolveStartupTimeout()
		if err != nil {
			t.Fatalf("no se esperaba error: %v", err)
		}
		if d != 2*time.Minute {
			t.Fatalf("esperaba 2m, obtuvo %s", d)
		}
	})

	t.Run("falla explicitamente ante formato invalido mencionando Docker", func(t *testing.T) {
		t.Setenv(startupTimeoutEnvVar, "lento")
		_, err := resolveStartupTimeout()
		if err == nil {
			t.Fatal("esperaba error por duracion invalida")
		}
		if !strings.Contains(err.Error(), "Docker") || !strings.Contains(err.Error(), startupTimeoutEnvVar) {
			t.Fatalf("el error debe mencionar Docker y %s, obtuvo: %v", startupTimeoutEnvVar, err)
		}
	})

	t.Run("falla explicitamente ante valor cero o negativo mencionando Docker", func(t *testing.T) {
		for _, val := range []string{"0s", "-5s"} {
			t.Setenv(startupTimeoutEnvVar, val)
			_, err := resolveStartupTimeout()
			if err == nil {
				t.Fatalf("esperaba error para valor %q", val)
			}
			if !strings.Contains(err.Error(), "Docker") || !strings.Contains(err.Error(), startupTimeoutEnvVar) {
				t.Fatalf("el error para %q debe mencionar Docker y %s, obtuvo: %v", val, startupTimeoutEnvVar, err)
			}
		}
	})
}
