#!/bin/bash
set -euo pipefail

MODE="${1:-daily}"
FECHA=$(date +"%Y%m%d_%H%M%S")
BACKUP_DIR="/backups"
NOMBRE_BASE="maderera_db_${FECHA}"
if [ "$MODE" = "--pre-deploy" ]; then
    NOMBRE_BASE="maderera_db_predeploy_${FECHA}"
fi

ARCHIVO_DUMP="${BACKUP_DIR}/${NOMBRE_BASE}.dump"
ARCHIVO_CIFRADO="${ARCHIVO_DUMP}.age"

mkdir -p "${BACKUP_DIR}"

echo "[$(date)] Iniciando respaldo de PostgreSQL (modo: ${MODE})..."

if [ -z "${DB_MIGRATOR_PASSWORD:-}" ]; then
    echo "ERROR: DB_MIGRATOR_PASSWORD no esta definida." >&2
    exit 1
fi

if [ -z "${BACKUP_AGE_PUBLIC_KEY:-}" ]; then
    echo "ERROR: BACKUP_AGE_PUBLIC_KEY no esta configurada. No se puede cifrar el respaldo." >&2
    exit 1
fi

# 1. Volcado comprimido con maderera_migrator
echo "[$(date)] Ejecutando pg_dump..."
PGPASSWORD="${DB_MIGRATOR_PASSWORD}" pg_dump \
  -h "${DB_HOST:-db}" \
  -p "${DB_PORT:-5432}" \
  -U "${DB_MIGRATOR_USER:-maderera_migrator}" \
  -d "${DB_NAME:-maderera_db}" \
  -Fc \
  -f "${ARCHIVO_DUMP}"

# 2. Cifrado asimetrico en reposo con age
echo "[$(date)] Cifrando respaldo con clave publica age..."
age -r "${BACKUP_AGE_PUBLIC_KEY}" -o "${ARCHIVO_CIFRADO}" "${ARCHIVO_DUMP}"
rm -f "${ARCHIVO_DUMP}"

echo "[$(date)] Respaldo cifrado exitosamente: ${ARCHIVO_CIFRADO}"

# 3. Sincronizacion remota si esta configurada (Cloudflare R2 / S3)
if [ -n "${BACKUP_REMOTE_DEST:-}" ] && [ "${BACKUP_REMOTE_DEST}" != "none" ]; then
    echo "[$(date)] Sincronizando respaldo hacia ${BACKUP_REMOTE_DEST}..."
    rclone copy "${ARCHIVO_CIFRADO}" "${BACKUP_REMOTE_DEST}" || echo "ADVERTENCIA: Fallo sincronizacion remota con rclone"
fi

# 4. Purgado local aplicando retencion de 7 dias (solo en modo diario)
if [ "$MODE" != "--pre-deploy" ]; then
    echo "[$(date)] Purgando respaldos locales mayores a 7 dias..."
    find "${BACKUP_DIR}" -name "*.dump.age" -type f -mtime +7 -delete || true
fi

# 5. Notificacion Heartbeat al monitor externo (Healthchecks.io)
if [ "$MODE" != "--pre-deploy" ] && [ -n "${BACKUP_HEARTBEAT_URL:-}" ]; then
    echo "[$(date)] Enviando ping exitoso al monitor externo..."
    curl -fsS -m 10 --retry 3 "${BACKUP_HEARTBEAT_URL}" || true
fi

echo "[$(date)] Respaldo finalizado exitosamente."
