package healthusecases_test

import (
	"context"
	"errors"
	"testing"

	healthdomain "maderera/backend/internal/health/domain"
	healthusecases "maderera/backend/internal/health/usecases"
)

type mockChecker struct {
	err error
}

func (m *mockChecker) PingDatabase(ctx context.Context) error {
	return m.err
}

func TestCheckHealthUseCase_Execute(t *testing.T) {
	t.Run("cuando la base de datos responde ok devuelve status ok", func(t *testing.T) {
		uc := healthusecases.NewCheckHealthUseCase(&mockChecker{err: nil})
		health := uc.Execute(context.Background())

		if health.Status != healthdomain.StatusOk {
			t.Errorf("esperaba status 'ok', obtuvo '%s'", health.Status)
		}
		if health.Database != healthdomain.StatusOk {
			t.Errorf("esperaba database 'ok', obtuvo '%s'", health.Database)
		}
	})

	t.Run("cuando la base de datos falla devuelve status degradado", func(t *testing.T) {
		uc := healthusecases.NewCheckHealthUseCase(&mockChecker{err: errors.New("timeout de conexion")})
		health := uc.Execute(context.Background())

		if health.Status != healthdomain.StatusDegraded {
			t.Errorf("esperaba status 'degraded', obtuvo '%s'", health.Status)
		}
		if health.Database != healthdomain.StatusError {
			t.Errorf("esperaba database 'error', obtuvo '%s'", health.Database)
		}
	})
}
