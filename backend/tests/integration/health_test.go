package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"maderera/backend/internal/health"
	"maderera/backend/internal/health/handlers/dto"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/logging"
	"maderera/backend/tests/integration/testdb"
)

func TestHealthEndpoint_Integration(t *testing.T) {
	ctx := context.Background()

	isCI := os.Getenv("CI") == "true" || os.Getenv("CI") == "1"
	skipIntegration := os.Getenv("SKIP_INTEGRATION") == "1"

	if isCI && skipIntegration {
		t.Fatalf("FALLO DE SEGURIDAD EN CI: SKIP_INTEGRATION=1 está estrictamente prohibido en entornos de integración continua (CI=true)")
		return
	}

	if skipIntegration {
		t.Skip("Omitiendo prueba con testcontainers por SKIP_INTEGRATION=1 explicito")
		return
	}

	testDB, err := testdb.SetupPostgres(ctx)
	if err != nil {
		t.Fatalf("FALLO CRITICO: Docker no es accesible para pruebas de integracion y SKIP_INTEGRATION no esta activo (en CI esta prohibido omitir): %v", err)
		return
	}
	defer func() {
		_ = testDB.Container.Terminate(ctx)
	}()

	pool := testDB.Pool
	if pool == nil {
		var err error
		pool, err = pgxpool.New(ctx, testDB.DatabaseURLApp)
		if err != nil {
			t.Fatalf("error conectando a postgres como maderera_app: %v", err)
		}
	}
	defer pool.Close()

	logger := logging.Setup("test")
	server := httpx.NewServer("0", logger)
	healthMod := health.New(pool)
	healthMod.RegisterRoutes(server.Router, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()

	server.Router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperaba codigo 200, obtuvo %d (body: %s)", rec.Code, rec.Body.String())
	}

	var res dto.HealthResponse
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("error decodificando json: %v", err)
	}

	if res.Status != "ok" || res.Database != "ok" {
		t.Errorf("esperaba status=ok y database=ok, obtuvo status=%s, database=%s", res.Status, res.Database)
	}
}
