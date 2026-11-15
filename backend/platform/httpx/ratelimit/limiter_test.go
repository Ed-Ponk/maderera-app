package ratelimit_test

import (
	"testing"
	"time"

	"maderera/backend/platform/httpx/ratelimit"
)

func TestMemoryRateLimiter_ProgressiveDelayAndLockout(t *testing.T) {
	limiter := ratelimit.NewMemoryRateLimiter(100, 10*time.Minute)
	key := "test@madererasjt.pe:192.168.1.50"

	// 1 a 4 intentos fallidos: sin bloqueo ni retardo
	for i := 1; i <= 4; i++ {
		locked, delay := limiter.RecordFailure(key)
		if locked || delay > 0 {
			t.Errorf("intento %d no deberia bloquear ni demorar", i)
		}
	}

	// 5to intento: 2s demora
	locked, delay := limiter.RecordFailure(key)
	if locked || delay != 2*time.Second {
		t.Errorf("5to intento esperaba delay=2s, obtuvo=%v, locked=%v", delay, locked)
	}

	// 6to intento: 5s demora
	locked, delay = limiter.RecordFailure(key)
	if locked || delay != 5*time.Second {
		t.Errorf("6to intento esperaba delay=5s, obtuvo=%v, locked=%v", delay, locked)
	}

	// 7mo intento: bloqueo duro (15 minutos)
	locked, delay = limiter.RecordFailure(key)
	if !locked || delay <= 0 {
		t.Errorf("7mo intento debio bloquear por 15 minutos, obtuvo locked=%v, delay=%v", locked, delay)
	}

	// Comprobar con Check()
	isLocked, remaining := limiter.Check(key)
	if !isLocked || remaining <= 0 {
		t.Errorf("Check() debio retornar locked=true, obtuvo locked=%v, remaining=%v", isLocked, remaining)
	}

	// Éxito en login limpia el bloqueo
	limiter.RecordSuccess(key)
	isLocked, _ = limiter.Check(key)
	if isLocked {
		t.Errorf("despues de RecordSuccess no deberia estar bloqueado")
	}
}

func TestMemoryRateLimiter_IsolationBetweenKeys(t *testing.T) {
	limiter := ratelimit.NewMemoryRateLimiter(100, 10*time.Minute)
	keyAttacker := "dueno@madererasjt.pe:10.0.0.1"
	keyLegitimate := "dueno@madererasjt.pe:192.168.1.100"

	// Atacante falla 8 veces y queda bloqueado
	for i := 0; i < 8; i++ {
		limiter.RecordFailure(keyAttacker)
	}

	lockedAttacker, _ := limiter.Check(keyAttacker)
	if !lockedAttacker {
		t.Fatalf("atacante deberia estar bloqueado")
	}

	// Usuario legítimo desde otra IP NO debe estar bloqueado
	lockedLegit, _ := limiter.Check(keyLegitimate)
	if lockedLegit {
		t.Fatalf("usuario legitimo no debe ser bloqueado por ataque desde otra IP")
	}
}
