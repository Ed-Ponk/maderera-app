.PHONY: help up down logs run-api run-web test test-arch build migrate clean

help:
	@echo "Maderera San Judas Tadeo - Comandos de Desarrollo"
	@echo "  make up        - Levanta la base de datos PostgreSQL 16 (compose.dev.yml)"
	@echo "  make down      - Detiene los contenedores de desarrollo"
	@echo "  make logs      - Muestra los logs del contenedor de base de datos"
	@echo "  make run-api   - Ejecuta la API de Go en local (puerto 8080)"
	@echo "  make run-web   - Ejecuta el Frontend Angular con proxy a la API (puerto 4200)"
	@echo "  make test      - Ejecuta todas las pruebas (unitarias, arquitectura, integracion)"
	@echo "  make test-arch - Valida las fronteras de arquitectura de backend y frontend"
	@echo "  make build     - Compila el binario de Go y los bundles de producción de Angular"
	@echo "  make migrate   - Ejecuta migraciones pendientes con rol maderera_migrator"

up:
	docker compose -f deploy/compose.dev.yml up -d db

down:
	docker compose -f deploy/compose.dev.yml down

logs:
	docker compose -f deploy/compose.dev.yml logs -f db

run-api:
	cd backend && go run cmd/api/main.go

run-web:
	cd frontend && npm start

test:
	cd backend && go test -v -race ./...
	cd frontend && npm run lint:boundaries

test-arch:
	cd backend && go test -v ./tests/arch/...
	cd frontend && npm run lint:boundaries

build:
	cd backend && go build -o bin/api cmd/api/main.go
	cd frontend && npm run build

migrate:
	cd backend && go run cmd/api/main.go --migrate-only

clean:
	rm -rf backend/bin/ frontend/dist/
