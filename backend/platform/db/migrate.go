package db

import (
	"database/sql"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func RunMigrations(databaseURL string, migrationFS fs.FS) error {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("error al abrir conexion para migraciones: %w", err)
	}
	defer db.Close()

	goose.SetBaseFS(migrationFS)

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("error al configurar dialecto postgres en goose: %w", err)
	}

	if err := goose.Up(db, "."); err != nil {
		return fmt.Errorf("error al ejecutar migraciones con goose: %w", err)
	}

	return nil
}
