package healthhandlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"maderera/backend/internal/health/handlers"
	"maderera/backend/internal/health/handlers/dto"
	healthusecases "maderera/backend/internal/health/usecases"
)

type mockChecker struct {
	err error
}

func (m *mockChecker) PingDatabase(ctx context.Context) error {
	return m.err
}

func TestHealthHandler_Check(t *testing.T) {
	t.Run("devuelve 200 y JSON con status ok", func(t *testing.T) {
		uc := healthusecases.NewCheckHealthUseCase(&mockChecker{err: nil})
		handler := healthhandlers.NewHealthHandler(uc)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()

		handler.Check(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("esperaba codigo 200, obtuvo %d", rec.Code)
		}

		var res dto.HealthResponse
		if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
			t.Fatalf("error decodificando json: %v", err)
		}

		if res.Status != "ok" || res.Database != "ok" {
			t.Errorf("esperaba status=ok database=ok, obtuvo status=%s database=%s", res.Status, res.Database)
		}
	})

	t.Run("devuelve 503 cuando la base de datos esta caida", func(t *testing.T) {
		uc := healthusecases.NewCheckHealthUseCase(&mockChecker{err: errors.New("db caida")})
		handler := healthhandlers.NewHealthHandler(uc)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()

		handler.Check(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("esperaba codigo 503, obtuvo %d", rec.Code)
		}

		var res dto.HealthResponse
		if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
			t.Fatalf("error decodificando json: %v", err)
		}

		if res.Status != "degraded" || res.Database != "error" {
			t.Errorf("esperaba status=degraded database=error, obtuvo status=%s database=%s", res.Status, res.Database)
		}
	})
}
