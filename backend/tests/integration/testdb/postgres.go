package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	migrations "maderera/backend/db/migrations"
	"maderera/backend/platform/db"
)

type TestDatabase struct {
	Container           *tcpostgres.PostgresContainer
	DatabaseURLMigrator string
	DatabaseURLApp      string
	Port                string
	Pool                *pgxpool.Pool
	dbName              string
	shared              *sharedPostgres
}

func (td *TestDatabase) Close(ctx context.Context) error {
	if td.Pool != nil {
		td.Pool.Close()
	}
	if td.shared != nil && td.dbName != "" {
		return td.shared.dropClone(ctx, td.dbName)
	}
	return nil
}

type sharedPostgres struct {
	container      *tcpostgres.PostgresContainer
	host           string
	port           string
	rootDB         *sql.DB
	migratorURLTpl string
	appURLTpl      string
	cloneSeq       uint64
}

const (
	defaultStartupTimeout = 90 * time.Second
	startupTimeoutEnvVar  = "TESTCONTAINERS_STARTUP_TIMEOUT"
)

func resolveStartupTimeout() (time.Duration, error) {
	raw, exists := os.LookupEnv(startupTimeoutEnvVar)
	if !exists || strings.TrimSpace(raw) == "" {
		return defaultStartupTimeout, nil
	}

	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf(
			"%s=%q tiene un formato inválido (ejemplos válidos: \"90s\", \"2m\"): si Docker tarda en responder, configure una duración positiva válida: %w",
			startupTimeoutEnvVar, raw, err,
		)
	}
	if d <= 0 {
		return 0, fmt.Errorf(
			"%s=%q debe ser mayor que cero (por defecto %s; aumente el valor si Docker está lento al arrancar)",
			startupTimeoutEnvVar, raw, defaultStartupTimeout,
		)
	}
	return d, nil
}

var (
	sharedMu   sync.Mutex
	sharedInst *sharedPostgres
)

func getOrCreateShared(ctx context.Context) (*sharedPostgres, error) {
	sharedMu.Lock()
	defer sharedMu.Unlock()

	if sharedInst != nil {
		return sharedInst, nil
	}

	startupTimeout, err := resolveStartupTimeout()
	if err != nil {
		return nil, err
	}

	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres_test_root"),
		testcontainers.WithWaitStrategyAndDeadline(startupTimeout,
			wait.ForSQL("5432/tcp", "pgx", func(host string, port network.Port) string {
				return fmt.Sprintf("postgres://postgres:postgres_test_root@%s:%s/postgres?sslmode=disable&connect_timeout=5", host, port.Port())
			}).
				WithStartupTimeout(startupTimeout).
				WithPollInterval(100*time.Millisecond).
				WithQuery("SELECT 1"),
		),
	)
	if err != nil {
		return nil, fmt.Errorf(
			"error al iniciar contenedor postgres compartido (timeout=%s; puede ser Docker lento o saturado, ajuste %s): %w",
			startupTimeout, startupTimeoutEnvVar, err,
		)
	}

	rootConnStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("error obteniendo connection string: %w", err)
	}

	dbRoot, err := sql.Open("pgx", rootConnStr)
	if err != nil {
		_ = pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("error abriendo conexion root: %w", err)
	}

	// Ping con backoff acotado (máx 10 segundos)
	var pingErr error
	for attempt := 0; attempt < 50; attempt++ {
		pingErr = dbRoot.PingContext(ctx)
		if pingErr == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if pingErr != nil {
		dbRoot.Close()
		_ = pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("error alcanzando contenedor postgres tras reintentos (root ping): %w", pingErr)
	}

	// 1. Crear extensiones, roles y base de datos plantilla ejecutando cada sentencia individualmente
	initStatements := []string{
		"CREATE EXTENSION IF NOT EXISTS btree_gist;",
		`DO $$
		BEGIN
			IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'maderera_migrator') THEN
				CREATE ROLE maderera_migrator WITH LOGIN PASSWORD 'migrator_test_pass' CREATEDB;
			END IF;
			IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'maderera_app') THEN
				CREATE ROLE maderera_app WITH LOGIN PASSWORD 'app_test_pass';
			END IF;
		END
		$$;`,
		"DROP DATABASE IF EXISTS maderera_template;",
		"CREATE DATABASE maderera_template OWNER maderera_migrator;",
		"GRANT ALL PRIVILEGES ON DATABASE maderera_template TO maderera_migrator;",
		"GRANT CONNECT ON DATABASE maderera_template TO maderera_app;",
	}
	for _, stmt := range initStatements {
		if _, err := dbRoot.ExecContext(ctx, stmt); err != nil {
			dbRoot.Close()
			_ = pgContainer.Terminate(ctx)
			return nil, fmt.Errorf("error configurando roles y template db (%s): %w", stmt, err)
		}
	}

	host, _ := pgContainer.Host(ctx)
	mappedPort, _ := pgContainer.MappedPort(ctx, "5432")

	templateMigratorConnStr := fmt.Sprintf("postgres://maderera_migrator:migrator_test_pass@%s:%s/maderera_template?sslmode=disable",
		host, mappedPort.Port())

	// 2. Configurar extensiones y privilegios por defecto en maderera_template ANTES de migrar
	migratorDB, err := sql.Open("pgx", templateMigratorConnStr)
	if err != nil {
		dbRoot.Close()
		_ = pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("error conectando como migrator a maderera_template: %w", err)
	}
	preMigrateSQL := `
		CREATE EXTENSION IF NOT EXISTS btree_gist;
		GRANT USAGE ON SCHEMA public TO maderera_app;
		ALTER DEFAULT PRIVILEGES FOR ROLE maderera_migrator IN SCHEMA public
			GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO maderera_app;
		ALTER DEFAULT PRIVILEGES FOR ROLE maderera_migrator IN SCHEMA public
			GRANT USAGE, SELECT ON SEQUENCES TO maderera_app;
	`
	if _, err := migratorDB.ExecContext(ctx, preMigrateSQL); err != nil {
		migratorDB.Close()
		dbRoot.Close()
		_ = pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("error configurando privilegios por defecto en maderera_template: %w", err)
	}
	migratorDB.Close()

	// 3. Correr migraciones en la base de datos plantilla (las migraciones aplican los REVOKE finos)
	if err := db.RunMigrations(templateMigratorConnStr, migrations.FS); err != nil {
		dbRoot.Close()
		_ = pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("error al correr migraciones en maderera_template: %w", err)
	}

	if _, err := dbRoot.ExecContext(ctx, "ALTER DATABASE maderera_template WITH is_template = true;"); err != nil {
		dbRoot.Close()
		_ = pgContainer.Terminate(ctx)
		return nil, fmt.Errorf("error marcando maderera_template como template: %w", err)
	}

	sharedInst = &sharedPostgres{
		container:      pgContainer,
		host:           host,
		port:           mappedPort.Port(),
		rootDB:         dbRoot,
		migratorURLTpl: fmt.Sprintf("postgres://maderera_migrator:migrator_test_pass@%s:%s/%%s?sslmode=disable", host, mappedPort.Port()),
		appURLTpl:      fmt.Sprintf("postgres://maderera_app:app_test_pass@%s:%s/%%s?sslmode=disable", host, mappedPort.Port()),
	}

	return sharedInst, nil
}

func (s *sharedPostgres) clone(ctx context.Context, t *testing.T) (*TestDatabase, error) {
	seq := atomic.AddUint64(&s.cloneSeq, 1)
	dbName := fmt.Sprintf("test_clone_%d_%d", os.Getpid(), seq)

	cloneSQL := fmt.Sprintf(`CREATE DATABASE "%s" WITH TEMPLATE maderera_template OWNER maderera_migrator;`, dbName)
	if _, err := s.rootDB.ExecContext(ctx, cloneSQL); err != nil {
		return nil, fmt.Errorf("error clonando base de datos desde template: %w", err)
	}

	grantStatements := []string{
		fmt.Sprintf(`GRANT ALL PRIVILEGES ON DATABASE "%s" TO maderera_migrator;`, dbName),
		fmt.Sprintf(`GRANT CONNECT ON DATABASE "%s" TO maderera_app;`, dbName),
	}
	for _, stmt := range grantStatements {
		if _, err := s.rootDB.ExecContext(ctx, stmt); err != nil {
			_ = s.dropClone(ctx, dbName)
			return nil, fmt.Errorf("error otorgando privilegios sobre clon %s (%s): %w", dbName, stmt, err)
		}
	}

	appConnStr := fmt.Sprintf(s.appURLTpl, dbName)
	migratorConnStr := fmt.Sprintf(s.migratorURLTpl, dbName)

	poolCfg, err := pgxpool.ParseConfig(appConnStr)
	if err != nil {
		_ = s.dropClone(ctx, dbName)
		return nil, fmt.Errorf("error parseando configuracion de app pool para clon: %w", err)
	}
	poolCfg.MaxConns = 25
	poolCfg.MinConns = 2

	appPool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		_ = s.dropClone(ctx, dbName)
		return nil, fmt.Errorf("error creando pool de app para clon: %w", err)
	}

	if err := appPool.Ping(ctx); err != nil {
		appPool.Close()
		_ = s.dropClone(ctx, dbName)
		return nil, fmt.Errorf("error alcanzando clon postgres (%s): %w", dbName, err)
	}

	td := &TestDatabase{
		Container:           s.container,
		DatabaseURLMigrator: migratorConnStr,
		DatabaseURLApp:      appConnStr,
		Port:                s.port,
		Pool:                appPool,
		dbName:              dbName,
		shared:              s,
	}

	if t != nil {
		t.Cleanup(func() {
			_ = td.Close(context.Background())
		})
	}

	return td, nil
}

func (s *sharedPostgres) dropClone(ctx context.Context, dbName string) error {
	dropSQL := fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE);`, dbName)
	_, err := s.rootDB.ExecContext(ctx, dropSQL)
	return err
}

// SetupTestDatabase inicializa el contenedor compartido por paquete (si no existe) y
// clona una base de datos limpia desde la plantilla maderera_template en milisegundos.
// Registra t.Cleanup para cerrar el pool y destruir el clon al terminar el test.
func SetupTestDatabase(t *testing.T) (*TestDatabase, error) {
	ctx := context.Background()
	shared, err := getOrCreateShared(ctx)
	if err != nil {
		return nil, err
	}
	return shared.clone(ctx, t)
}

// SetupPostgres mantiene compatibilidad para pruebas que invocan directamente la función
// sin referencia a testing.T, usando la base de datos clonada del contenedor compartido.
func SetupPostgres(ctx context.Context) (*TestDatabase, error) {
	shared, err := getOrCreateShared(ctx)
	if err != nil {
		return nil, err
	}
	return shared.clone(ctx, nil)
}

