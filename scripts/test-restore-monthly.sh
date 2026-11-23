#!/bin/bash
# scripts/test-restore-monthly.sh
# Verificacion periodica / mensual de restaurabilidad de respaldos cifrados con age.
# No asume que la clave privada vive en el VPS; la recibe como parametro o variable de entorno.
# Levanta un contenedor efimero temporal, valida integridad y limpia todo rastro al finalizar.

set -euo pipefail

AGE_PRIVATE_KEY_FILE="${1:-${AGE_PRIVATE_KEY_FILE:-}}"
BACKUP_FILE="${2:-${BACKUP_FILE:-}}"

echo "==================================================================="
echo "  Maderera San Judas Tadeo - Prueba de Restauracion de Respaldo"
echo "==================================================================="

# 1. Validar que la clave privada age fue provista y existe
if [ -z "$AGE_PRIVATE_KEY_FILE" ]; then
    echo "ERROR: Debe especificar la ruta al archivo con la clave privada age." >&2
    echo "Uso: $0 <ruta_a_clave_privada_age> [ruta_a_archivo_backup.dump.age]" >&2
    echo "O defina la variable AGE_PRIVATE_KEY_FILE." >&2
    exit 1
fi

if [ ! -f "$AGE_PRIVATE_KEY_FILE" ]; then
    echo "ERROR: El archivo de clave privada '$AGE_PRIVATE_KEY_FILE' no existe." >&2
    exit 1
fi

# 2. Localizar archivo de respaldo .dump.age si no fue provisto
TEMP_DIR=$(mktemp -d /tmp/maderera_restore_test_XXXXXX)
TEMP_DUMP="${TEMP_DIR}/restore_payload.dump"
TEST_CONTAINER="maderera_test_restore_$$"
TEST_NET="maderera_test_net_$$"

# Asegurar limpieza incondicional al salir (exito o error)
cleanup() {
    echo "[Limpieza] Destruyendo contenedor y datos temporales descifrados..."
    rm -rf "${TEMP_DIR}"
    docker rm -f "${TEST_CONTAINER}" >/dev/null 2>&1 || true
    docker network rm "${TEST_NET}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

if [ -z "$BACKUP_FILE" ]; then
    echo "[1/5] Localizando ultimo respaldo en volumen de Docker maderera_backup_data..."
    LATEST_BACKUP=$(docker run --rm -v maderera_backup_data:/backups alpine:3.20 sh -c "ls -t /backups/*.dump.age 2>/dev/null | head -n 1" || true)
    if [ -z "$LATEST_BACKUP" ]; then
        echo "ERROR: No se encontraron archivos *.dump.age en el volumen maderera_backup_data." >&2
        exit 1
    fi
    echo "Respaldo detectado: $LATEST_BACKUP"
    # Copiar el archivo cifrado a nuestro directorio temporal
    docker run --rm -v maderera_backup_data:/backups -v "${TEMP_DIR}:/out" alpine:3.20 cp "$LATEST_BACKUP" /out/target.dump.age
    BACKUP_FILE="${TEMP_DIR}/target.dump.age"
fi

if [ ! -f "$BACKUP_FILE" ]; then
    echo "ERROR: El archivo de respaldo '$BACKUP_FILE' no existe." >&2
    exit 1
fi

# 3. Descifrar con age en entorno hermetico
echo "[2/5] Descifrando volcado con clave privada age..."
# Usamos un contenedor ligero con age para garantizar independencia de binarios en el host
docker run --rm \
    -v "$(dirname "$(realpath "$AGE_PRIVATE_KEY_FILE")"):/keys:ro" \
    -v "$(dirname "$(realpath "$BACKUP_FILE")"):/backups:ro" \
    -v "${TEMP_DIR}:/out" \
    alpine:3.20 sh -c "
        apk add --no-cache age >/dev/null 2>&1 && \
        age -d -i '/keys/$(basename "$AGE_PRIVATE_KEY_FILE")' '/backups/$(basename "$BACKUP_FILE")' > /out/restore_payload.dump
    "

if [ ! -s "$TEMP_DUMP" ]; then
    echo "ERROR: El volcado descifrado esta vacio o fallo el descifrado con age." >&2
    exit 1
fi
echo "✓ Respaldo descifrado exitosamente en memoria temporal."

# 4. Iniciar contenedor PostgreSQL 16 efimero sin persistencia
echo "[3/5] Iniciando base de datos efimera de prueba..."
docker network create "${TEST_NET}" >/dev/null
docker run -d \
    --name "${TEST_CONTAINER}" \
    --network "${TEST_NET}" \
    -e POSTGRES_DB=maderera_restore_verify \
    -e POSTGRES_USER=postgres \
    -e POSTGRES_PASSWORD=restore_verify_pass_2026 \
    postgres:16-alpine >/dev/null

echo "Esperando que el PostgreSQL efimero este listo..."
until docker exec "${TEST_CONTAINER}" pg_isready -U postgres -d maderera_restore_verify >/dev/null 2>&1; do
    sleep 1
done

# 5. Restaurar el volcado con pg_restore
echo "[4/5] Restaurando volcado con pg_restore..."
docker cp "${TEMP_DUMP}" "${TEST_CONTAINER}:/tmp/restore.dump"
# Borramos inmediatamente el archivo descifrado del host para minimizar exposicion
rm -f "${TEMP_DUMP}"

# Ejecutar restauracion
docker exec "${TEST_CONTAINER}" pg_restore \
    -U postgres \
    -d maderera_restore_verify \
    --no-owner \
    --no-acl \
    /tmp/restore.dump || true

# 6. Ejecutar bateria de verificacion de integridad SQL
echo "[5/5] Validando integridad de datos restaurados..."

TOTAL_USERS=$(docker exec "${TEST_CONTAINER}" psql -U postgres -d maderera_restore_verify -t -A -c "SELECT count(*) FROM users;")
TOTAL_WAREHOUSES=$(docker exec "${TEST_CONTAINER}" psql -U postgres -d maderera_restore_verify -t -A -c "SELECT count(*) FROM warehouses;")
TOTAL_VARIANTS=$(docker exec "${TEST_CONTAINER}" psql -U postgres -d maderera_restore_verify -t -A -c "SELECT count(*) FROM variants;")
TOTAL_DOCS=$(docker exec "${TEST_CONTAINER}" psql -U postgres -d maderera_restore_verify -t -A -c "SELECT count(*) FROM movement_documents;")

echo "-------------------------------------------------------------------"
echo "  Resultados de Integridad de la Base Restaurada:"
echo "  - Usuarios:           $TOTAL_USERS"
echo "  - Sedes:              $TOTAL_WAREHOUSES"
echo "  - Variantes Catalogo: $TOTAL_VARIANTS"
echo "  - Documentos Kardex:  $TOTAL_DOCS"
echo "-------------------------------------------------------------------"

# Comprobaciones minimas de consistencia
if [ "$TOTAL_USERS" -lt 1 ]; then
    echo "ERROR DE INTEGRIDAD: No se recuperaron usuarios en la base restaurada." >&2
    exit 1
fi

if [ "$TOTAL_WAREHOUSES" -lt 1 ]; then
    echo "ERROR DE INTEGRIDAD: No se recuperaron sedes en la base restaurada." >&2
    exit 1
fi

# Notificacion opcional de Heartbeat
if [ -n "${BACKUP_RESTORE_HEARTBEAT_URL:-}" ]; then
    echo "Enviando ping exitoso de restauracion al monitor externo..."
    curl -fsS -m 10 --retry 3 "${BACKUP_RESTORE_HEARTBEAT_URL}" || true
fi

echo "==================================================================="
echo "  ✓ PRUEBA DE RESTAURACION MENSUAL EXITOSA Y CERTIFICADA"
echo "==================================================================="
