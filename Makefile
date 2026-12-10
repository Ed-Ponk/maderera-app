SHELL := /bin/bash
.PHONY: help check-env check-docker up down logs reset-db run-api run-web test test-arch build migrate clean

ENV_FILE ?= .env

ifneq (,$(wildcard $(ENV_FILE)))
    include $(ENV_FILE)
    export
endif

ifneq (,$(wildcard /home/linuxbrew/.linuxbrew/bin/go))
    export PATH := /home/linuxbrew/.linuxbrew/bin:$(PATH)
else ifneq (,$(wildcard /home/linuxbrew/.linuxbrew/Cellar/go/1.26.11/libexec/bin/go))
    export PATH := /home/linuxbrew/.linuxbrew/Cellar/go/1.26.11/libexec/bin:$(PATH)
endif

# Paralelismo de paquetes en go test (-p N).
# Hipótesis operativa no demostrada: en local (WSL2 con Docker Desktop) se fija en 1 por defecto
# para reducir la contención y churn de puertos efímeros en la pila de red virtual NAT.
# En CI se ejecuta libre (sin -p) por defecto para aprovechar concurrencia multinúcleo.
ifeq ($(CI),true)
    GO_TEST_PKG_PARALLEL ?=
else ifeq ($(CI),1)
    GO_TEST_PKG_PARALLEL ?=
else
    GO_TEST_PKG_PARALLEL ?= 1
endif
GO_TEST_PARALLEL_FLAG = $(if $(GO_TEST_PKG_PARALLEL),-p $(GO_TEST_PKG_PARALLEL),)

COMPOSE = docker compose --env-file $(ENV_FILE) -f deploy/compose.dev.yml
WITH_ENV = set -a; [ -f $(ENV_FILE) ] && . ./$(ENV_FILE); set +a;

help:
	@echo "Maderera San Judas Tadeo - Comandos de Desarrollo"
	@echo "  make check-env - Valida existencia y coherencia de contraseñas en .env"
	@echo "  make up        - Levanta PostgreSQL 16 usando docker compose --env-file .env"
	@echo "  make down      - Detiene los contenedores de desarrollo"
	@echo "  make logs      - Muestra los logs del contenedor de base de datos"
	@echo "  make reset-db  - Reinicia la base de datos (down -v, up, wait healthy, migrate)"
	@echo "  make run-api   - Ejecuta la API de Go exportando .env (puerto 8080 en 127.0.0.1)"
	@echo "  make run-web   - Ejecuta el Frontend Angular con proxy a la API (puerto 4200)"
	@echo "  make test      - Ejecuta todas las pruebas exportando .env"
	@echo "  make test-arch - Valida las fronteras de arquitectura de backend y frontend"
	@echo "  make build     - Compila el binario de Go y los bundles de producción de Angular"
	@echo "  make migrate   - Ejecuta migraciones pendientes con rol maderera_migrator"

check-env:
	@if [ ! -f $(ENV_FILE) ]; then \
		echo "ERROR: El archivo $(ENV_FILE) no existe. Copie .env.example: cp .env.example $(ENV_FILE)" >&2; \
		exit 1; \
	fi
	@if [ -z "$$DB_MIGRATOR_PASSWORD" ] || [ -z "$$DB_APP_PASSWORD" ]; then \
		echo "ERROR: DB_MIGRATOR_PASSWORD y DB_APP_PASSWORD deben estar definidas en $(ENV_FILE)" >&2; \
		exit 1; \
	fi
	@if [ -n "$$DATABASE_URL_MIGRATOR" ]; then \
		case "$$DATABASE_URL_MIGRATOR" in \
			*:"$$DB_MIGRATOR_PASSWORD"@*) ;; \
			*) echo "ERROR: La contrasena en DATABASE_URL_MIGRATOR no coincide con DB_MIGRATOR_PASSWORD. Deje DATABASE_URL_MIGRATOR vacia en $(ENV_FILE) para construirla automaticamente." >&2; exit 1 ;; \
		esac; \
	fi
	@if [ -n "$$DATABASE_URL" ]; then \
		case "$$DATABASE_URL" in \
			*:"$$DB_APP_PASSWORD"@*) ;; \
			*) echo "ERROR: La contrasena en DATABASE_URL no coincide con DB_APP_PASSWORD. Deje DATABASE_URL vacia en $(ENV_FILE) para construirla automaticamente." >&2; exit 1 ;; \
		esac; \
	fi

check-docker:
	@if [ "$$SKIP_INTEGRATION" = "1" ] && [ "$$CI" != "true" ] && [ "$$CI" != "1" ]; then \
		echo "==> SKIP_INTEGRATION=1 detectado: Omitiendo verificacion de Docker daemon."; \
	else \
		docker info >/dev/null 2>&1 || { \
			echo "ERROR: Docker daemon no esta corriendo o no es accesible." >&2; \
			echo "Para ejecutar pruebas sin Docker (fuera de CI), use: SKIP_INTEGRATION=1 make test" >&2; \
			exit 1; \
		}; \
		echo "==> Docker daemon accesible y operativo."; \
	fi

up: check-env
	$(COMPOSE) up -d db

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f db

reset-db: check-env
	@echo "==> Reiniciando volumen de base de datos de desarrollo..."
	$(COMPOSE) down -v
	$(COMPOSE) up -d db
	@echo "==> Esperando que PostgreSQL alcance estado saludable (healthy)..."
	@until [ "$$(docker inspect --format='{{json .State.Health.Status}}' maderera_db_dev 2>/dev/null)" = '"healthy"' ]; do \
		sleep 1; \
	done
	@echo "==> PostgreSQL listo. Aplicando migraciones..."
	$(MAKE) migrate
	@echo "==> Base de datos reiniciada y migrada exitosamente."

run-api: check-env
	$(WITH_ENV) cd backend && go run cmd/api/main.go

run-web:
	cd frontend && npm start

test: check-env check-docker
	@echo "==> Ejecutando pruebas de Backend..."
	@set -o pipefail; \
	TMP_LOG=$$(mktemp); \
	$(WITH_ENV) cd backend && go test -v -count=1 -race $(GO_TEST_PARALLEL_FLAG) ./... 2>&1 | tee "$$TMP_LOG"; \
	GO_EXIT=$$?; \
	PASS_COUNT=$$(grep -c -E "^[[:space:]]*--- PASS:" "$$TMP_LOG" || true); \
	FAIL_COUNT=$$(grep -c -E "^[[:space:]]*--- FAIL:" "$$TMP_LOG" || true); \
	SKIP_COUNT=$$(grep -c -E "^[[:space:]]*--- SKIP:" "$$TMP_LOG" || true); \
	rm -f "$$TMP_LOG"; \
	echo ""; \
	echo "==> Resumen Backend: PASS: $$PASS_COUNT | FAIL: $$FAIL_COUNT | SKIP: $$SKIP_COUNT"; \
	if [ "$$GO_EXIT" -ne 0 ]; then \
		echo "ERROR: Fallaron pruebas en backend (exit code $$GO_EXIT)" >&2; \
		exit $$GO_EXIT; \
	fi; \
	if [ "$$SKIP_COUNT" -gt 0 ] && [ "$$SKIP_INTEGRATION" != "1" ]; then \
		echo "ERROR: Se detectaron pruebas omitidas (SKIP: $$SKIP_COUNT) sin SKIP_INTEGRATION=1 explicito." >&2; \
		exit 1; \
	fi
	@echo ""
	@echo "==> Validando fronteras arquitectonicas de Frontend..."
	cd frontend && npm run lint:boundaries
	@echo ""
	@echo "==> Ejecutando pruebas de Frontend..."
	cd frontend && npm test

test-arch:
	cd backend && go test -v ./tests/arch/...
	cd frontend && npm run lint:boundaries

build:
	cd backend && go build -o bin/api cmd/api/main.go
	cd frontend && npm run build

migrate: check-env
	$(WITH_ENV) cd backend && go run cmd/api/main.go --migrate-only

clean:
	rm -rf backend/bin/ frontend/dist/
