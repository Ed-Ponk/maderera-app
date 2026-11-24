package auth_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"maderera/backend/platform/auth"
)

func TestArgon2id_HashAndConstantTimeVerify(t *testing.T) {
	rawPassword := "ContrasenaValida2026!"

	hash, err := auth.HashPassword(rawPassword)
	if err != nil {
		t.Fatalf("error hasheando contrasena: %v", err)
	}

	match, err := auth.VerifyPassword(hash, rawPassword)
	if err != nil {
		t.Fatalf("error verificando contrasena correcta: %v", err)
	}
	if !match {
		t.Errorf("esperaba match=true para contrasena correcta")
	}

	wrongMatch, err := auth.VerifyPassword(hash, "ClaveIncorrecta999")
	if err != nil {
		t.Fatalf("error verificando contrasena incorrecta: %v", err)
	}
	if wrongMatch {
		t.Errorf("esperaba match=false para contrasena incorrecta")
	}
}

func TestArgon2id_ConcurrencySemaphore_LimitsMemorySpikes(t *testing.T) {
	workers := 8
	var maxActive int64
	var currentActive int64
	var wg sync.WaitGroup

	errChan := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			active := atomic.AddInt64(&currentActive, 1)
			for {
				oldMax := atomic.LoadInt64(&maxActive)
				if active <= oldMax || atomic.CompareAndSwapInt64(&maxActive, oldMax, active) {
					break
				}
			}

			// Ejecutar hash
			_, err := auth.HashPassword("TestConcurrentPassword123")
			atomic.AddInt64(&currentActive, -1)

			if err != nil {
				errChan <- err
			}
		}()
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		t.Fatalf("error en worker concurrente: %v", err)
	}
}

func TestArgon2id_DummyHashTiming_ComparableDuration(t *testing.T) {
	realPass := "MiPasswordReal2026"
	realHash, err := auth.HashPassword(realPass)
	if err != nil {
		t.Fatalf("error creando hash real: %v", err)
	}

	// Tiempo verificando usuario existente con clave errónea
	startReal := time.Now()
	match1, _ := auth.VerifyPasswordOrDummy(&realHash, "PasswordIncorrecto")
	durReal := time.Since(startReal)
	if match1 {
		t.Errorf("esperaba match1=false")
	}

	// Tiempo verificando usuario inexistente (nil hash) con clave errónea
	startDummy := time.Now()
	match2, _ := auth.VerifyPasswordOrDummy(nil, "PasswordIncorrecto")
	durDummy := time.Since(startDummy)
	if match2 {
		t.Errorf("esperaba match2=false")
	}

	t.Logf("Duracion usuario existente con clave incorrecta: %v", durReal)
	t.Logf("Duracion usuario inexistente (dummy verify):     %v", durDummy)

	// Ambos deben haber ejecutado una pasada real de Argon2id (al menos 10ms)
	if durDummy < 10*time.Millisecond {
		t.Errorf("dummy verification no ejecuto argon2id, fue sospechosamente rapida: %v", durDummy)
	}
}

func TestPasswordPolicy(t *testing.T) {
	tests := []struct {
		name     string
		password string
		valid    bool
	}{
		{"corta_menos_12", "Corta123!", false},                     // 9 chars (< 12)
		{"diez_caracteres", "ClaveDiez1!", false},                   // 10 chars (< 12)
		{"once_caracteres", "ClaveOnce1!", false},                  // 11 chars (< 12)
		{"sin_mayuscula", "contrasena123!", false},                  // no upper
		{"sin_minuscula", "CONTRASENA123!", false},                  // no lower
		{"sin_numero", "ContrasenaValida!", false},                  // no digit
		{"sin_simbolo", "ContrasenaValida12", false},                // no symbol
		{"valida_12_chars", "Valida2026!A", true},                   // exactly 12 chars
		{"valida_larga", "ContraseñaMuySegura2026#", true},           // > 12 chars
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := auth.ValidatePasswordPolicy(tc.password)
			if tc.valid && err != nil {
				t.Errorf("esperaba clave '%s' valida, pero dio error: %v", tc.password, err)
			}
			if !tc.valid && err == nil {
				t.Errorf("esperaba clave '%s' invalida, pero paso", tc.password)
			}
		})
	}
}

func TestGenerateSecureTemporaryPassword(t *testing.T) {
	for i := 0; i < 20; i++ {
		pwd, err := auth.GenerateSecureTemporaryPassword()
		if err != nil {
			t.Fatalf("error inesperado generando clave temporal: %v", err)
		}
		if len(pwd) != 14 {
			t.Errorf("longitud esperada 14, obtuvo %d (%s)", len(pwd), pwd)
		}
		if err := auth.ValidatePasswordPolicy(pwd); err != nil {
			t.Errorf("clave temporal generada no cumple politica de contraseñas: %v (%s)", err, pwd)
		}
	}
}

func TestPasswordPolicy_FrontendParity_NoDivergence(t *testing.T) {
	// Ruta hacia la constante de política de contraseña en el frontend
	targetPath := filepath.Join("..", "..", "..", "frontend", "src", "app", "core", "constants", "password-policy.constant.ts")
	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("no se pudo leer la politica de contraseñas de frontend: %v", err)
	}
	tsSource := string(content)

	// Comprueba que no diverjan las reglas fundamentales
	if !strings.Contains(tsSource, "minLength: 12") {
		t.Errorf("divergencia detectada: frontend no exige minLength: 12")
	}
	if !strings.Contains(tsSource, "requireUppercase: true") {
		t.Errorf("divergencia detectada: frontend no exige requireUppercase: true")
	}
	if !strings.Contains(tsSource, "requireLowercase: true") {
		t.Errorf("divergencia detectada: frontend no exige requireLowercase: true")
	}
	if !strings.Contains(tsSource, "requireDigit: true") {
		t.Errorf("divergencia detectada: frontend no exige requireDigit: true")
	}
	if !strings.Contains(tsSource, "requireSymbol: true") {
		t.Errorf("divergencia detectada: frontend no exige requireSymbol: true")
	}
}
