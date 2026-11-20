package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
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
}

func SetupPostgres(ctx context.Context) (*TestDatabase, error) {
	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("maderera_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres_test_root"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(90*time.Second),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("error al iniciar contenedor postgres: %w", err)
	}

	rootConnStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, fmt.Errorf("error obteniendo connection string: %w", err)
	}

	// 1. Inicializar extensiones y roles con reintentos limpios
	var dbRoot *sql.DB
	var pingErr error
	for attempt := 0; attempt < 180; attempt++ {
		dbRoot, err = sql.Open("pgx", rootConnStr)
		if err == nil {
			pingErr = dbRoot.PingContext(ctx)
			if pingErr == nil {
				break
			}
			dbRoot.Close()
		}
		time.Sleep(200 * time.Millisecond)
	}
	if pingErr != nil || dbRoot == nil {
		return nil, fmt.Errorf("error alcanzando contenedor postgres tras reintentos (root ping): %w", pingErr)
	}
	defer dbRoot.Close()

	initSQL := `
		CREATE EXTENSION IF NOT EXISTS btree_gist;

		CREATE ROLE maderera_migrator WITH LOGIN PASSWORD 'migrator_test_pass';
		CREATE ROLE maderera_app WITH LOGIN PASSWORD 'app_test_pass';

		GRANT ALL PRIVILEGES ON DATABASE maderera_test TO maderera_migrator;
		GRANT ALL ON SCHEMA public TO maderera_migrator;

		GRANT CONNECT ON DATABASE maderera_test TO maderera_app;
		GRANT USAGE ON SCHEMA public TO maderera_app;
		ALTER DEFAULT PRIVILEGES FOR ROLE maderera_migrator IN SCHEMA public
			GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO maderera_app;
		ALTER DEFAULT PRIVILEGES FOR ROLE maderera_migrator IN SCHEMA public
			GRANT USAGE, SELECT ON SEQUENCES TO maderera_app;
	`
	if _, err := dbRoot.ExecContext(ctx, initSQL); err != nil {
		return nil, fmt.Errorf("error configurando extensiones y roles: %w", err)
	}

	host, _ := pgContainer.Host(ctx)
	mappedPort, _ := pgContainer.MappedPort(ctx, "5432")

	migratorConnStr := fmt.Sprintf("postgres://maderera_migrator:migrator_test_pass@%s:%s/maderera_test?sslmode=disable",
		host, mappedPort.Port())
	appConnStr := fmt.Sprintf("postgres://maderera_app:app_test_pass@%s:%s/maderera_test?sslmode=disable",
		host, mappedPort.Port())

	// 2. Correr migraciones con maderera_migrator
	if err := db.RunMigrations(migratorConnStr, migrations.FS); err != nil {
		return nil, fmt.Errorf("error al correr migraciones con migrator: %w", err)
	}

	// 3. Crear pool para maderera_app y verificar disponibilidad real con ping antes de devolverlo
	poolCfg, err := pgxpool.ParseConfig(appConnStr)
	if err != nil {
		return nil, fmt.Errorf("error parseando configuracion de app pool: %w", err)
	}
	poolCfg.MaxConns = 25
	poolCfg.MinConns = 2

	var appPool *pgxpool.Pool
	for attempt := 0; attempt < 180; attempt++ {
		appPool, err = pgxpool.NewWithConfig(ctx, poolCfg)
		if err == nil {
			pingErr = appPool.Ping(ctx)
			if pingErr == nil {
				break
			}
			appPool.Close()
		}
		time.Sleep(200 * time.Millisecond)
	}
	if pingErr != nil || appPool == nil {
		return nil, fmt.Errorf("error alcanzando contenedor postgres tras reintentos (app pool ping): %w", pingErr)
	}

	return &TestDatabase{
		Container:           pgContainer,
		DatabaseURLMigrator: migratorConnStr,
		DatabaseURLApp:      appConnStr,
		Port:                mappedPort.Port(),
		Pool:                appPool,
	}, nil
}
