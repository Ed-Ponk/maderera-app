package ratelimit

import (
	"sync"
	"time"
)

// Documentacion de Arquitectura / Riesgo Aceptado:
// El rate limiting se gestiona en memoria local del proceso Go con expiracion automatica
// de entradas y tope maximo de capacidad.
// RIESGO ACEPTADO: El estado de intentos fallidos se reinicia si la instancia de la API
// se reinicia. Dado el entorno de servidor VPS unico y volumen moderado (<5 usuarios
// simultaneos), esta solucion elimina dependencias externas complejas (como Redis)
// manteniendo la proteccion contra ataques de fuerza bruta en patio.

type attemptEntry struct {
	failures  int
	lastFail  time.Time
	lockUntil time.Time
}

type MemoryRateLimiter struct {
	mu         sync.Mutex
	entries    map[string]*attemptEntry
	maxEntries int
	entryTTL   time.Duration
}

func NewMemoryRateLimiter(maxEntries int, entryTTL time.Duration) *MemoryRateLimiter {
	if maxEntries <= 0 {
		maxEntries = 5000
	}
	if entryTTL <= 0 {
		entryTTL = 30 * time.Minute
	}

	return &MemoryRateLimiter{
		entries:    make(map[string]*attemptEntry),
		maxEntries: maxEntries,
		entryTTL:   entryTTL,
	}
}

// Check verifica si la clave (email+ip) se encuentra bloqueada por exceso de intentos.
func (r *MemoryRateLimiter) Check(key string) (bool, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, exists := r.entries[key]
	if !exists {
		return false, 0
	}

	now := time.Now()
	if now.Before(entry.lockUntil) {
		return true, entry.lockUntil.Sub(now)
	}

	return false, 0
}

// RecordFailure incrementa los intentos fallidos y calcula el bloqueo o demora progresiva.
// Regla progresiva por (email + IP):
// - 1 a 4 fallos: sin retardo (0s)
// - 5 fallos: retardo progresivo de 2 segundos
// - 6 fallos: retardo progresivo de 5 segundos
// - 7+ fallos: bloqueo duro de 15 minutos (429 Too Many Requests)
func (r *MemoryRateLimiter) RecordFailure(key string) (bool, time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()

	// Control de capacidad: si alcanzamos el tope maximo, purgar entradas expiradas
	if len(r.entries) >= r.maxEntries {
		r.cleanupExpiredLocked(now)
	}

	entry, exists := r.entries[key]
	if !exists {
		entry = &attemptEntry{}
		r.entries[key] = entry
	}

	// Si ya paso el TTL de inactividad, reiniciar conteo
	if !entry.lastFail.IsZero() && now.Sub(entry.lastFail) > r.entryTTL {
		entry.failures = 0
		entry.lockUntil = time.Time{}
	}

	entry.failures++
	entry.lastFail = now

	if entry.failures >= 7 {
		entry.lockUntil = now.Add(15 * time.Minute)
		return true, 15 * time.Minute
	} else if entry.failures == 6 {
		return false, 5 * time.Second
	} else if entry.failures == 5 {
		return false, 2 * time.Second
	}

	return false, 0
}

// RecordSuccess limpia los intentos fallidos de la clave tras un inicio de sesion exitoso.
func (r *MemoryRateLimiter) RecordSuccess(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.entries, key)
}

func (r *MemoryRateLimiter) cleanupExpiredLocked(now time.Time) {
	for k, e := range r.entries {
		if now.Sub(e.lastFail) > r.entryTTL && now.After(e.lockUntil) {
			delete(r.entries, k)
		}
	}
}
