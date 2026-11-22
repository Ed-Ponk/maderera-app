package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	migrations "maderera/backend/db/migrations"
	auditRepos "maderera/backend/internal/audit/repositories"
	"maderera/backend/internal/catalog"
	"maderera/backend/internal/health"
	"maderera/backend/internal/identity"
	"maderera/backend/internal/imports"
	"maderera/backend/internal/inventory"
	"maderera/backend/internal/notifications"
	"maderera/backend/platform/clock"
	"maderera/backend/platform/config"
	"maderera/backend/platform/db"
	"maderera/backend/platform/httpx"
	"maderera/backend/platform/httpx/middleware"
	"maderera/backend/platform/logging"
)

func main() {
	migrateOnly := flag.Bool("migrate-only", false, "Ejecuta unicamente las migraciones de base de datos y finaliza")
	recoverOwner := flag.String("recover-owner", "", "Genera una contrasena temporal de emergencia para el dueno y finaliza")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error cargando configuracion: %v\n", err)
		os.Exit(1)
	}

	logger := logging.Setup(cfg.Environment)

	// Caso de ejecucion exclusiva para servicio de migraciones (rol maderera_migrator)
	if *migrateOnly {
		if cfg.DatabaseURLMigrator == "" {
			logger.Error("DATABASE_URL_MIGRATOR es requerida para ejecutar migraciones")
			os.Exit(1)
		}
		logger.Info("Iniciando ejecucion de migraciones de base de datos...")
		if err := db.RunMigrations(cfg.DatabaseURLMigrator, migrations.FS); err != nil {
			logger.Error("Fallo critico al aplicar migraciones", slog.Any("error", err))
			os.Exit(1)
		}
		logger.Info("Migraciones aplicadas exitosamente.")
		os.Exit(0)
	}

	ctx := context.Background()
	var pool *pgxpool.Pool

	if cfg.DatabaseURL != "" {
		p, err := db.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.Warn("No se pudo conectar inmediatamente a la base de datos", slog.Any("error", err))
		} else {
			pool = p
			defer pool.Close()
			logger.Info("Pool de conexiones a PostgreSQL inicializado exitosamente.")
		}
	} else {
		logger.Warn("DATABASE_URL no configurada. El servicio iniciara en modo degradado.")
	}

	// Caso comando administrativo CLI: Recuperacion de emergencia del Dueno
	if *recoverOwner != "" {
		if pool == nil {
			logger.Error("Conexion a base de datos requerida para --recover-owner")
			os.Exit(1)
		}
		identityMod := identity.New(pool, cfg)
		tempPass, err := identityMod.RecoverOwnerUC.Execute(ctx, *recoverOwner)
		if err != nil {
			logger.Error("Fallo en recuperacion de emergencia del dueno", slog.Any("error", err))
			os.Exit(1)
		}
		fmt.Printf("Contraseña temporal generada para Dueño (%s): %s\n", *recoverOwner, tempPass)
		os.Exit(0)
	}

	server := httpx.NewServer(cfg.Address(), logger)

	// Inicializacion de modulos
	var identityMod *identity.Module
	var authMW func(http.Handler) http.Handler
	if pool != nil {
		identityMod = identity.New(pool, cfg)
		authMW = middleware.RequireAuth(cfg.JWTSecret, identityMod.UserRepo)

		// Siembra automatica del Dueno inicial en primer inicio (solo si tabla users esta vacia)
		if err := identityMod.BootstrapOwnerUC.Execute(ctx, cfg.InitialOwnerEmail, cfg.InitialOwnerPassword, cfg.InitialOwnerName); err != nil {
			logger.Warn("Advertencia en siembra de dueno inicial", slog.Any("error", err))
		}
		identityMod.RegisterRoutes(server.Router)

		pwdMW := middleware.RequirePasswordChangeCleared()
		catalogMod := catalog.New(pool, cfg)
		catalogMod.RegisterRoutes(server.Router, authMW, pwdMW)

		inventoryMod := inventory.New(pool, cfg, clock.NewRealClock())
		inventoryMod.RegisterRoutes(server.Router, authMW, pwdMW)

		notificationsMod := notifications.New(pool, cfg)
		notificationsMod.RegisterRoutes(server.Router, authMW, pwdMW)
		go notificationsMod.Worker.Start(ctx)

		auditRepo := auditRepos.NewAuditRepository(pool)
		importsMod := imports.New(pool, cfg, catalogMod.Repo, inventoryMod.Repo, inventoryMod.ImportOpeningUC, auditRepo)
		importsMod.RegisterRoutes(server.Router, authMW, pwdMW)
	}

	healthMod := health.New(pool)
	pwdMW := middleware.RequirePasswordChangeCleared()
	healthMod.RegisterRoutes(server.Router, authMW, pwdMW)

	logger.Info("Maderera San Judas Tadeo API lista", slog.String("addr", cfg.Address()))
	if err := server.Start(); err != nil {
		logger.Error("Error al detener servidor HTTP", slog.Any("error", err))
		os.Exit(1)
	}
}
