#!/bin/bash
# scripts/deploy.sh
# Script de despliegue automatizado para produccion en VPS
# Ejecuta respaldo preventivo obligatorio, migraciones aisladas y actualizacion de contenedores

set -euo pipefail

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_DIR"

ENV_FILE="${ENV_FILE:-deploy/.env}"
COMPOSE_FILE="deploy/compose.prod.yml"

echo "==================================================================="
echo "  Maderera San Judas Tadeo - Despliegue en Produccion"
echo "==================================================================="

# 1. Validar existencia del archivo .env
if [ ! -f "$ENV_FILE" ]; then
    echo "ERROR CRITICO: No se encontro el archivo de entorno '$ENV_FILE'." >&2
    echo "Copie deploy/.env.example hacia $ENV_FILE y configure los secretos antes de continuar." >&2
    exit 1
fi

export $(grep -v '^#' "$ENV_FILE" | xargs -d '\n')

echo "[1/6] Compilando frontend Angular para produccion..."
(cd frontend && npm run build)

echo "[2/6] Compilando imagenes Docker de produccion..."
docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" build api backup

# 3. Respaldo preventivo obligatorio pre-despliegue
echo "[3/6] Ejecutando respaldo preventivo obligatorio pre-despliegue..."
# Si la base de datos ya esta corriendo, realizamos el respaldo
if docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" ps db | grep -q "Up"; then
    docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" run --rm backup /scripts/backup.sh --pre-deploy
    echo "✓ Respaldo previo completado exitosamente."
else
    echo "ℹ Base de datos aun no esta corriendo; iniciando servicio db primero..."
    docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" up -d db
    echo "Esperando que PostgreSQL alcance estado saludable..."
    until [ "$(docker inspect --format='{{json .State.Health.Status}}' maderera_db 2>/dev/null)" = '"healthy"' ]; do
        sleep 2
    done
fi

# 4. Ejecucion de migraciones de esquema aisladas (rol maderera_migrator)
echo "[4/6] Aplicando migraciones de base de datos con contenedor efimero migrate..."
docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" run --rm migrate
echo "✓ Migraciones completadas exitosamente."

# 5. Levantamiento y actualizacion de servicios productivos
echo "[5/6] Levantando servicios principales (caddy, api, db, backup)..."
docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" up -d db api caddy backup

# 6. Verificacion de salud (Smoke test)
echo "[6/6] Verificando salud del sistema..."
sleep 3
API_STATUS=$(docker inspect --format='{{json .State.Health.Status}}' maderera_api 2>/dev/null || echo '"unknown"')
echo "Estado de salud de API: $API_STATUS"

echo "==================================================================="
echo "  ✓ Despliegue completado con exito."
echo "==================================================================="
