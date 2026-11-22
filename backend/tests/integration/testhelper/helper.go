package testhelper

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog"
	"maderera/backend/internal/health"
	"maderera/backend/internal/identity"
	"maderera/backend/internal/imports"
	"maderera/backend/internal/inventory"
	"maderera/backend/internal/notifications"
	"maderera/backend/platform/clock"
	"maderera/backend/platform/config"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/logging"
	"maderera/backend/tests/integration/testdb"
)

const DefaultTestSecret = "test_secret_key_with_at_least_32_characters_1234567890"

type TestEnv struct {
	Ctx       context.Context
	DB        *testdb.TestDatabase
	Pool      *pgxpool.Pool
	Config    *config.Config
	Identity  *identity.Module
	Health    *health.Module
	Catalog       *catalog.Module
	Inventory     *inventory.Module
	Notifications *notifications.Module
	Imports       *imports.Module
	Router        http.Handler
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

	pool := testDB.Pool
	if pool == nil {
		var err error
		pool, err = pgxpool.New(ctx, testDB.DatabaseURLApp)
		if err != nil {
			t.Fatalf("error conectando como maderera_app: %v", err)
		}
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

	inventoryMod := inventory.New(pool, cfg, clock.NewRealClock())
	inventoryMod.RegisterRoutes(server.Router, authMW, pwdMW)

	notificationsMod := notifications.New(pool, cfg)
	notificationsMod.RegisterRoutes(server.Router, authMW, pwdMW)

	auditRepo := auditRepos.NewAuditRepository(pool)
	importsMod := imports.New(pool, cfg, catalogMod.Repo, inventoryMod.Repo, inventoryMod.ImportOpeningUC, auditRepo)
	importsMod.RegisterRoutes(server.Router, authMW, pwdMW)

	return &TestEnv{
		Ctx:           ctx,
		DB:            testDB,
		Pool:          pool,
		Config:        cfg,
		Identity:      identityMod,
		Health:        healthMod,
		Catalog:       catalogMod,
		Inventory:     inventoryMod,
		Notifications: notificationsMod,
		Imports:       importsMod,
		Router:        server.Router,
	}
}

// WaitForBlocked sondea PostgreSQL hasta que al menos minBlocked sesiones estén bloqueadas por blockerPID.
// Espera 3 ms entre consultas para evitar busy-wait y liberar CPU mientras detecta locks rápidamente.
// Comprueba el error del Scan en cada iteración y falla inmediatamente via t.Fatalf si la consulta falla.
// Si se provee customQuery, la ejecuta; de lo contrario usa la consulta estándar sobre pg_blocking_pids.
func WaitForBlocked(ctx context.Context, t *testing.T, pool *pgxpool.Pool, blockerPID int, minBlocked int, customQuery ...string) {
	t.Helper()

	query := `
		SELECT count(*)
		FROM pg_stat_activity
		WHERE $1 = ANY(pg_blocking_pids(pid))
	`
	if len(customQuery) > 0 && customQuery[0] != "" {
		query = customQuery[0]
	}

	start := time.Now()
	for time.Since(start) < 5*time.Second {
		var blockedCount int
		err := pool.QueryRow(ctx, query, blockerPID).Scan(&blockedCount)
		if err != nil {
			t.Fatalf("error en consulta de contención en PostgreSQL (pid=%d): %v", blockerPID, err)
		}
		if blockedCount >= minBlocked {
			return
		}
		time.Sleep(3 * time.Millisecond)
	}

	t.Fatalf("polling determinista agotado tras 5s: no se confirmó contención en PostgreSQL (esperados >= %d bloqueados por pid=%d)", minBlocked, blockerPID)
}

