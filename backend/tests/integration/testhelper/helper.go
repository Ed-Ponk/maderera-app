package testhelper

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"maderera/backend/internal/catalog"
	"maderera/backend/internal/health"
	"maderera/backend/internal/identity"
	"maderera/backend/platform/config"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/logging"
	"maderera/backend/tests/integration/testdb"
)

const DefaultTestSecret = "test_secret_key_with_at_least_32_characters_1234567890"

type TestEnv struct {
	Ctx      context.Context
	DB       *testdb.TestDatabase
	Pool     *pgxpool.Pool
	Config   *config.Config
	Identity *identity.Module
	Health   *health.Module
	Catalog  *catalog.Module
	Router   http.Handler
}

func SetupTestEnv(t *testing.T) *TestEnv {
	t.Helper()
	ctx := context.Background()

	isCI := os.Getenv("CI") == "true" || os.Getenv("CI") == "1"
	skipIntegration := os.Getenv("SKIP_INTEGRATION") == "1"

	if isCI && skipIntegration {
		t.Fatalf("FALLO DE SEGURIDAD EN CI: SKIP_INTEGRATION=1 está estrictamente prohibido en entornos de integración continua (CI=true)")
		return nil
	}

	if skipIntegration {
		t.Skip("Omitiendo prueba de integracion por SKIP_INTEGRATION=1 explicito")
		return nil
	}

	testDB, err := testdb.SetupPostgres(ctx)
	if err != nil {
		t.Fatalf("FALLO CRITICO: Docker no es accesible para pruebas de integracion y SKIP_INTEGRATION no esta activo (en CI esta prohibido omitir): %v", err)
		return nil
	}
	t.Cleanup(func() {
		_ = testDB.Container.Terminate(ctx)
	})

	pool, err := pgxpool.New(ctx, testDB.DatabaseURLApp)
	if err != nil {
		t.Fatalf("error conectando como maderera_app: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
	})

	cfg := &config.Config{
		Environment:        "test",
		JWTSecret:          DefaultTestSecret,
		CookieSecure:       false,
		RefreshGracePeriod: 10 * time.Second,
		AllowedOrigins:     []string{"http://localhost:4200"},
		TrustedProxies:     []string{"127.0.0.1/32", "192.0.2.1/32"},
	}

	logger := logging.Setup("test")
	server := httpx.NewServer("0", logger)

	identityMod := identity.New(pool, cfg)
	identityMod.RegisterRoutes(server.Router)

	authMW := middleware.RequireAuth(cfg.JWTSecret, identityMod.UserRepo)
	pwdMW := middleware.RequirePasswordChangeCleared()
	healthMod := health.New(pool)
	healthMod.RegisterRoutes(server.Router, authMW, pwdMW)

	catalogMod := catalog.New(pool, cfg)
	catalogMod.RegisterRoutes(server.Router, authMW, pwdMW)

	return &TestEnv{
		Ctx:      ctx,
		DB:       testDB,
		Pool:     pool,
		Config:   cfg,
		Identity: identityMod,
		Health:   healthMod,
		Catalog:  catalogMod,
		Router:   server.Router,
	}
}
