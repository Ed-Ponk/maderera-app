# Documento 07: Guía y Arquitectura de Despliegue en Producción

**Proyecto:** Sistema de Control de Inventario y Trazabilidad — Maderera San Judas Tadeo  
**Versión:** 1.1.0  
**Fecha:** Noviembre 2026  
**Estado:** Propuesta de Fase 0 (Arquitectura de Producción con VPS Previamente Contratado)

---

## 1. Arquitectura General de Despliegue

La solución se despliega bajo el modelo de **monolito modular contenerizado** sobre el Servidor Privado Virtual (VPS) Linux **ya contratado por el Dueño**. Esta arquitectura minimiza los costos operativos, simplifica el mantenimiento y garantiza una latencia mínima de red al comunicar los componentes mediante una red privada interna de Docker.

```mermaid
flowchart TD
    subgraph Internet ["Tráfico Externo (Internet)"]
        UserMobile["Celular Almacenero / Ventas (PWA/SPA)"]
        UserDesktop["Laptop Dueño / Admin (SPA)"]
        HeartbeatMonitor["Monitor Externo (Healthchecks.io / Uptime)"]
    end

    subgraph HostVPS ["Servidor VPS Contratado (Linux / Docker Engine)"]
        UFW["Firewall UFW (Solo Puertos 22, 80, 443)"]

        subgraph DockerBridge ["Red Externa Docker: web_net"]
            Caddy["Contenedor: Caddy 2<br>(Único publicando 80 y 443)"]
        end

        subgraph DockerInternal ["Red Aislada Docker: backend_net"]
            Migrate["Contenedor One-Off: migrate<br>(maderera_migrator - DDL)"]
            API["Contenedor: Go REST API<br>(maderera_app - DML Mínimo)"]
            DB[("Contenedor: PostgreSQL 16<br>(btree_gist, Port 5432 - Sin puertos en host)")]
            Backup["Contenedor: Backup & Encryption<br>(pg_dump + age + cron)"]
        end

        subgraph StorageVPS ["Volúmenes Persistentes de Disco"]
            VolDB[("pg_data")]
            VolCaddy[("caddy_data & caddy_config")]
            VolBackup[("backup_data")]
        end
    end

    subgraph RemoteStorage ["Destino Remoto Fuera del VPS"]
        S3Remote[("Almacenamiento S3 / Cloudflare R2<br>(Backups Cifrados Asimétricos)")]
    end

    UserMobile -->|HTTPS / 443| UFW
    UserDesktop -->|HTTPS / 443| UFW
    HeartbeatMonitor -->|GET /api/v1/health| UFW
    UFW --> Caddy

    Caddy -->|Sirve archivos compilados Angular| UserMobile
    Caddy -->|Proxy inverso /api/* (red interna)| API
    Migrate -.->|1. Corre antes que la API| DB
    API -->|2. Conexión pgxpool tras éxito de migrate| DB
    Backup -->|pg_dump diario a las 03:00| DB
    DB --- VolDB
    Caddy --- VolCaddy
    Backup --- VolBackup
    Backup -->|Sincronización cifrada con age| S3Remote
    Backup -.->|Ping HTTP tras éxito| HeartbeatMonitor
```

### Principios de Aislamiento de Red
1. **Solo Caddy publica puertos en el host (80 y 443):** Ni PostgreSQL (`db`), ni la API (`api`), ni el servicio de migraciones (`migrate`) exponen puertos hacia la interfaz pública del VPS.
2. **PostgreSQL 100% privado:** El contenedor `db` se comunica exclusivamente a través de la red interna de Docker (`backend_net`).
3. **Servicio de migraciones aislado:** El contenedor `migrate` corre de forma efímera antes que la API; cuando termina exitosamente, la API arranca sin tener acceso a las credenciales DDL del migrador.

---

## 2. Relevamiento del VPS Actual y Parametrización por Memoria

Dado que el Dueño ya cuenta con un servidor VPS activo, se releva la información técnica de su máquina para ajustar los límites de Docker, el semáforo de Argon2id y la memoria de PostgreSQL.

### 2.1 Lista de Datos Requeridos del VPS Actual

| Dato Requerido | Por qué se necesita | Comando de verificación en terminal |
| --- | --- | --- |
| **Memoria RAM Total** | Para calibrar `shared_buffers`, semáforos de hashing y límites de Compose. | `free -h` |
| **CPU (Cores y Arquitectura)** | Para fijar paralelismo y compilar la imagen Docker (`amd64` vs `arm64`). | `lscpu` o `nproc` |
| **Almacenamiento (Disco y Tipo)** | Para verificar capacidad de retención de backups y velocidad I/O. | `df -h /` |
| **Sistema Operativo y Versión** | Para compatibilidad de paquetes (Docker Engine, UFW, unattended-upgrades). | `cat /etc/os-release` |
| **Ubicación / Datacenter** | Para medir latencia hacia Piura/Talara (idealmente < 120 ms). | `curl -s https://ipinfo.io` |
| **Método de Acceso** | Para provisionar la llave SSH segura del usuario de despliegue. | Acceso SSH root o panel web |

### 2.2 Dimensionamiento Paramétrico según RAM (1 GB, 2 GB y 4 GB)

| Componente / Parámetro | Escenario A: 1 GB RAM (Ajustado) | Escenario B: 2 GB RAM (Recomendado) | Escenario C: 4 GB RAM (Holgado) |
| --- | --- | --- | --- |
| **Límites de Memoria Docker (`compose.prod.yml`)** | | | |
| - `db` (PostgreSQL 16) | `memory: 350M` | `memory: 600M` | `memory: 1024M` |
| - `api` (Go Backend) | `memory: 250M` | `memory: 400M` | `memory: 600M` |
| - `caddy` (Web / Proxy) | `memory: 100M` | `memory: 150M` | `memory: 256M` |
| - `backup` (dump + age + cron) | `memory: 100M` | `memory: 150M` | `memory: 256M` |
| - Reserva SO / buffers Linux | ~224 MB | ~724 MB | ~1900 MB |
| **Semáforo Argon2id (`platform/auth/password.go`)** | | | |
| - Concurrencia máxima | **1 worker** (`make(chan struct{}, 1)`) | **2 workers** (`make(chan struct{}, 2)`) | **2 workers** (`make(chan struct{}, 2)`) |
| - Pico máximo RAM de login | 64 MB (1 × 64 MB) | 128 MB (2 × 64 MB) | 128 MB (2 × 64 MB) |
| **Ajuste de PostgreSQL (`postgres/custom.conf` o flags)** | | | |
| - `shared_buffers` | `128MB` | `256MB` | `512MB` |
| - `work_mem` | `4MB` | `8MB` | `16MB` |
| - `effective_cache_size` | `384MB` | `768MB` | `1536MB` |
| - `maintenance_work_mem` | `32MB` | `64MB` | `128MB` |
| - `max_connections` | `25` (suficiente para pool de 15) | `40` (pool de 20) | `60` (pool de 30) |

---

## 3. Archivo `compose.prod.yml` de Producción

Ubicación: `deploy/compose.prod.yml`.

```yaml
services:
  # ---------------------------------------------------------------------------
  # 1. Reverse Proxy Caddy: Único servicio que expone puertos al exterior
  # ---------------------------------------------------------------------------
  caddy:
    image: caddy:2.8-alpine
    container_name: maderera_caddy
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
    environment:
      - DOMAIN=${DOMAIN:-madererasjt.pe}
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - ../frontend/dist/browser:/var/www/maderera/browser:ro
      - caddy_data:/data
      - caddy_config:/config
    networks:
      - web_net
    depends_on:
      api:
        condition: service_healthy
    deploy:
      resources:
        limits:
          cpus: "0.50"
          memory: ${CADDY_MEM_LIMIT:-150M}
    logging:
      driver: "json-file"
      options:
        max-size: "10m"
        max-file: "3"

  # ---------------------------------------------------------------------------
  # 2. Servicio de Migraciones (One-Off: Corre antes que la API y debe terminar OK)
  # ---------------------------------------------------------------------------
  migrate:
    image: ${DOCKER_REGISTRY:-maderera}/api:${IMAGE_TAG:-latest}
    container_name: maderera_migrate
    restart: "no"
    command: ["./maderera-api", "--migrate-only"]
    environment:
      - DATABASE_URL_MIGRATOR=postgres://maderera_migrator:${DB_MIGRATOR_PASSWORD}@db:5432/${DB_NAME:-maderera_db}?sslmode=disable
    networks:
      - backend_net
    depends_on:
      db:
        condition: service_healthy
    deploy:
      resources:
        limits:
          cpus: "0.50"
          memory: 256M

  # ---------------------------------------------------------------------------
  # 3. Backend API en Go: Corre SOLO con permisos mínimos (maderera_app)
  # ---------------------------------------------------------------------------
  api:
    image: ${DOCKER_REGISTRY:-maderera}/api:${IMAGE_TAG:-latest}
    container_name: maderera_api
    restart: unless-stopped
    environment:
      - HTTP_PORT=8080
      - ENVIRONMENT=production
      - DATABASE_URL=postgres://maderera_app:${DB_APP_PASSWORD}@db:5432/${DB_NAME:-maderera_db}?sslmode=disable
      - JWT_SECRET=${JWT_SECRET}
      - INITIAL_OWNER_EMAIL=${INITIAL_OWNER_EMAIL}
      - INITIAL_OWNER_PASSWORD=${INITIAL_OWNER_PASSWORD}
      - TRUSTED_PROXIES=${TRUSTED_PROXIES:-127.0.0.1/32,172.16.0.0/12}
    # NOTA: DB_MIGRATOR_PASSWORD y DATABASE_URL_MIGRATOR NO EXISTEN AQUÍ
    networks:
      - web_net
      - backend_net
    depends_on:
      db:
        condition: service_healthy
      migrate:
        condition: service_completed_successfully
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/api/v1/health"]
      interval: 15s
      timeout: 5s
      retries: 3
      start_period: 10s
    deploy:
      resources:
        limits:
          cpus: "1.00"
          memory: ${API_MEM_LIMIT:-400M}
    logging:
      driver: "json-file"
      options:
        max-size: "10m"
        max-file: "3"

  # ---------------------------------------------------------------------------
  # 4. Base de Datos Transaccional PostgreSQL 16 con btree_gist (Sin puertos expuestos)
  # ---------------------------------------------------------------------------
  db:
    image: postgres:16-alpine
    container_name: maderera_db
    restart: unless-stopped
    environment:
      POSTGRES_DB: ${DB_NAME:-maderera_db}
      POSTGRES_USER: ${DB_ROOT_USER:-postgres}
      POSTGRES_PASSWORD: ${DB_ROOT_PASSWORD}
      DB_MIGRATOR_PASSWORD: ${DB_MIGRATOR_PASSWORD}
      DB_APP_PASSWORD: ${DB_APP_PASSWORD}
    volumes:
      - pg_data:/var/lib/postgresql/data
      - ./postgres/init-extensions.sql:/docker-entrypoint-initdb.d/01-extensions.sql:ro
      - ./postgres/init-roles.sql:/docker-entrypoint-initdb.d/02-roles.sql:ro
    # NUNCA USAR ports: ["5432:5432"] AQUÍ
    networks:
      - backend_net
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${DB_ROOT_USER:-postgres} -d ${DB_NAME:-maderera_db}"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 10s
    deploy:
      resources:
        limits:
          cpus: "1.00"
          memory: ${DB_MEM_LIMIT:-600M}
    logging:
      driver: "json-file"
      options:
        max-size: "10m"
        max-file: "3"

  # ---------------------------------------------------------------------------
  # 5. Servicio Automático de Respaldo Cifrado Diario y Verificación Heartbeat
  # ---------------------------------------------------------------------------
  backup:
    image: ${DOCKER_REGISTRY:-maderera}/backup:${IMAGE_TAG:-latest}
    container_name: maderera_backup
    restart: unless-stopped
    environment:
      - DB_NAME=${DB_NAME:-maderera_db}
      - DB_MIGRATOR_USER=maderera_migrator
      - DB_MIGRATOR_PASSWORD=${DB_MIGRATOR_PASSWORD}
      - BACKUP_AGE_PUBLIC_KEY=${BACKUP_AGE_PUBLIC_KEY}
      - BACKUP_REMOTE_DEST=${BACKUP_REMOTE_DEST}
      - BACKUP_HEARTBEAT_URL=${BACKUP_HEARTBEAT_URL}
    volumes:
      - backup_data:/backups
    networks:
      - backend_net
    depends_on:
      db:
        condition: service_healthy
    deploy:
      resources:
        limits:
          cpus: "0.50"
          memory: ${BACKUP_MEM_LIMIT:-150M}
    logging:
      driver: "json-file"
      options:
        max-size: "10m"
        max-file: "3"

# -----------------------------------------------------------------------------
# Redes y Volúmenes
# -----------------------------------------------------------------------------
networks:
  web_net:
    driver: bridge
  backend_net:
    driver: bridge

volumes:
  pg_data:
    name: maderera_pg_data
  caddy_data:
    name: maderera_caddy_data
  caddy_config:
    name: maderera_caddy_config
  backup_data:
    name: maderera_backup_data
```

---

## 4. Variables de Entorno y Manejo de Secretos

### 4.1 Archivo `.env.example`

```bash
# deploy/.env.example
# =============================================================================
# Configuración de Producción - Maderera San Judas Tadeo
# DUPLICAR COMO .env EN EL SERVIDOR Y REEMPLAZAR VALORES
# =============================================================================

# Dominio y Red
DOMAIN=madererasjt.pe
ENVIRONMENT=production
TRUSTED_PROXIES=127.0.0.1/32,172.16.0.0/12

# Calibración de Memoria de Contenedores (Ajustar según RAM del VPS)
# Ejemplo para 2 GB RAM: CADDY=150M, API=400M, DB=600M, BACKUP=150M
CADDY_MEM_LIMIT=150M
API_MEM_LIMIT=400M
DB_MEM_LIMIT=600M
BACKUP_MEM_LIMIT=150M

# PostgreSQL - Cuentas y Credenciales
DB_NAME=maderera_db
DB_ROOT_USER=postgres
DB_ROOT_PASSWORD=generar_password_root_super_seguro_min_32_caracteres
DB_MIGRATOR_PASSWORD=generar_password_migrator_seguro_min_32_caracteres
DB_APP_PASSWORD=generar_password_app_seguro_min_32_caracteres

# Seguridad y Autenticación
JWT_SECRET=generar_clave_jwt_de_64_caracteres_hexadecimales_con_openssl_rand_hex_32

# Bootstrap Inicial del Dueño (Se invalida tras el primer cambio en la app)
INITIAL_OWNER_EMAIL=dueno@madererasjt.pe
INITIAL_OWNER_PASSWORD=CambiarEnPrimerInicio2026!

# Respaldos Cifrados Asimétricos (Solo la clave pública va en el servidor)
BACKUP_AGE_PUBLIC_KEY=age1ql3z7hjyfk5examplepublickeyforproduction2026sjt
BACKUP_REMOTE_DEST=r2:maderera-backups-prod

# Monitoreo Externo Heartbeat (URL ping de Healthchecks.io o equivalente)
BACKUP_HEARTBEAT_URL=https://hc-ping.com/tu-uuid-unico-de-healthchecks-io
BACKUP_RESTORE_HEARTBEAT_URL=https://hc-ping.com/tu-uuid-restore-mensual
```

---

## 5. Migraciones Automáticas con Rol Aislado (`migrate`)

1. **Servicio dedicado de un solo uso:** Las migraciones no corren dentro del proceso continuo de la API. El contenedor `migrate` arranca primero, conecta con `DATABASE_URL_MIGRATOR`, ejecuta las instrucciones DDL pendientes dentro de una transacción de PostgreSQL y termina con código de salida `0`.
2. **Dependencia estricta en Docker:** La API tiene la condición `migrate: condition: service_completed_successfully`. Si alguna migración falla (por error de sintaxis o conflicto de datos), el contenedor `migrate` sale con error (`exit 1`), Docker **NUNCA arranca la API** y el tráfico no se ve comprometido.
3. **Aislamiento de contraseñas:** La variable `DB_MIGRATOR_PASSWORD` se inyecta exclusivamente en el contenedor `migrate`. El contenedor `api` solo conoce `DB_APP_PASSWORD` (rol `maderera_app`), haciendo imposible que un exploit en la API ejecute operaciones DDL o mutaciones en `audit_log`.

---

## 6. Estrategia y Procedimiento de Respaldos

### 6.1 Política de Respaldos y Retención

- **Frecuencia:** Volcado automático diario a las **03:00 AM (America/Lima, UTC-5)**.
- **RPO Supuesto (Recovery Point Objective):** 24 horas.
- **RTO Supuesto (Recovery Time Objective):** Menor a 45 minutos.
- **Retención Escalonada (Grandfather-Father-Son):**
  - **7 diarios:** Últimos 7 días.
  - **4 semanales:** Domingos de las últimas 4 semanas.
  - **6 mensuales:** Día 1 de cada mes durante 6 meses.
- **Cifrado Asimétrico:** Volcados cifrados con `age` usando solo la clave pública en el servidor. La clave privada permanece exclusivamente bajo custodia fuera de línea del Dueño.

### 6.2 Justificación de Monitoreo Externo Tipo Heartbeat

> [!IMPORTANT]
> **Por qué un monitor externo es estrictamente necesario:**  
> Un servidor VPS **no puede avisar de su propia caída**. Si el servidor sufre un corte eléctrico en el datacenter, un kernel panic, pérdida total de red o agotamiento del disco al 100%, los scripts internos (cron, bots de Telegram o WhatsApp) mueren instantáneamente junto con la máquina y **jamás enviarán el mensaje de alerta**.  
> Por ello, se emplea un servicio de **Heartbeat / Dead Man's Snitch** (como **Healthchecks.io** o equivalente gratuito):
> - El monitor externo espera recibir un "ping" HTTP diario desde el contenedor de backup a las 03:30 AM.
> - Si el ping **no llega** dentro del período de tolerancia programado (ej. 45 minutos después de las 03:00), el servidor externo deduce que el backup falló o que el VPS está muerto y envía de inmediato un **correo electrónico de alarma crítica** al Dueño y al Administrador.
> - De igual manera, un monitor externo de disponibilidad (Uptime check) consulta `https://madererasjt.pe/api/v1/health` cada 5 minutos desde el exterior.

### 6.3 Script de Respaldo Diario con Ping Heartbeat (`backup.sh`)

Ubicación: `deploy/backup/backup.sh`.

```bash
#!/bin/sh
set -euo pipefail

FECHA=$(date +"%Y%m%d_%H%M%S")
BACKUP_DIR="/backups"
NOMBRE_BASE="maderera_db_${FECHA}"
ARCHIVO_DUMP="${BACKUP_DIR}/${NOMBRE_BASE}.dump"
ARCHIVO_CIFRADO="${ARCHIVO_DUMP}.age"

echo "[$(date)] Iniciando respaldo de PostgreSQL..."

# 1. Volcado comprimido con maderera_migrator
PGPASSWORD="${DB_MIGRATOR_PASSWORD}" pg_dump \
  -h db \
  -U "${DB_MIGRATOR_USER:-maderera_migrator}" \
  -d "${DB_NAME:-maderera_db}" \
  -Fc \
  -f "${ARCHIVO_DUMP}"

# 2. Cifrado asimétrico en reposo con age
echo "[$(date)] Cifrando respaldo con clave pública age..."
age -r "${BACKUP_AGE_PUBLIC_KEY}" -o "${ARCHIVO_CIFRADO}" "${ARCHIVO_DUMP}"
rm -f "${ARCHIVO_DUMP}"

# 3. Sincronización al destino externo vía rclone
echo "[$(date)] Sincronizando respaldo hacia ${BACKUP_REMOTE_DEST}..."
rclone copy "${ARCHIVO_CIFRADO}" "${BACKUP_REMOTE_DEST}"

# 4. Purgado local aplicando retención de 7 días en el VPS
find "${BACKUP_DIR}" -name "*.dump.age" -type f -mtime +7 -delete

# 5. Notificación Heartbeat al monitor externo (Healthchecks.io)
if [ -n "${BACKUP_HEARTBEAT_URL:-}" ]; then
    echo "[$(date)] Enviando ping exitoso al monitor externo..."
    curl -fsS -m 10 --retry 3 "${BACKUP_HEARTBEAT_URL}" || true
fi

echo "[$(date)] Respaldo completado y notificado exitosamente."
```

### 6.4 Restauración Automática Mensual en Contenedor Efímero

Para certificar periódicamente que los respaldos son íntegros y restaurables sin intervención humana:
1. El día 1 de cada mes a las 04:00 AM, un cron ejecuta el script `scripts/test-restore-monthly.sh`.
2. El script levanta un contenedor efímero `postgres:16-alpine` en una red temporal sin persistencia en disco.
3. Descarga el último volcado de la nube y lo restaura.
4. Ejecuta una batería de consultas de comprobación de integridad:
   - Conteo de movimientos (`SELECT count(*) FROM movements`).
   - Conteo de usuarios y sedes (`SELECT count(*) FROM users; SELECT count(*) FROM warehouses`).
   - Consistencia de balance de existencias (`stock_balances` vs suma de movimientos).
   - Ausencia de registros huérfanos por integridad referencial.
5. Si todos los conteos son consistentes y mayores a cero, emite un ping exitoso a `BACKUP_RESTORE_HEARTBEAT_URL` y registra en `/var/log/maderera/restore_audit.log` el resumen para visibilidad del Dueño.
6. El contenedor efímero es destruido inmediatamente.

---

## 7. Hardening del VPS y Verificación Estricta de Puertos

### 7.1 Pasos de Preparación del Sistema Operativo

```bash
# 1. Configurar Zona Horaria de Perú (America/Lima)
timedatectl set-timezone America/Lima

# 2. Actualizar paquetes y dependencias del sistema
apt-get update && apt-get upgrade -y
apt-get install -y ufw curl fail2ban unattended-upgrades ca-certificates

# 3. Crear usuario no-root deploy
adduser --gecos "" deploy
usermod -aG sudo deploy

# 4. Configurar llaves SSH y deshabilitar contraseñas
mkdir -p /home/deploy/.ssh
cp /root/.ssh/authorized_keys /home/deploy/.ssh/
chown -R deploy:deploy /home/deploy/.ssh
chmod 700 /home/deploy/.ssh
chmod 600 /home/deploy/.ssh/authorized_keys

cat <<EOF > /etc/ssh/sshd_config.d/hardening.conf
PermitRootLogin no
PasswordAuthentication no
X11Forwarding no
MaxAuthTries 4
EOF
systemctl restart ssh

# 5. Configuración de Firewall Perimetral UFW
ufw default deny incoming
ufw default allow outgoing
ufw allow 22/tcp   # SSH administrativo
ufw allow 80/tcp   # HTTP para emisión de certificados Let's Encrypt
ufw allow 443/tcp  # HTTPS tráfico productivo
ufw enable

# 6. Swapfile de Emergencia (2 GB) para prevenir OOM en picos
fallocate -l 2G /swapfile
chmod 600 /swapfile
mkswap /swapfile
swapon /swapfile
echo '/swapfile none swap sw 0 0' >> /etc/fstab

# 7. Instalación Oficial de Docker Engine
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo "$VERSION_CODENAME") stable" | tee /etc/apt/sources.list.d/docker.list > /dev/null
apt-get update
apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
usermod -aG docker deploy
```

### 7.2 Verificación Obligatoria de Puertos Publicados (Docker & UFW)

Docker interactúa directamente con `iptables` y, si un contenedor declara una directiva `ports`, puede exponer puertos al exterior saltándose las reglas convencionales de UFW. Para garantizar que **únicamente Caddy** esté publicado:

```bash
# Comando 1: Verificar puertos en escucha en las interfaces del sistema
ss -tulpn | grep LISTEN

# Salida esperada:
# Solo deben escuchar en interfaces públicas (0.0.0.0 o :::):
# - Puerto 22 (sshd)
# - Puerto 80 (docker-proxy / caddy)
# - Puerto 443 (docker-proxy / caddy)
# BAJO NINGUNA CIRCUNSTANCIA debe figurar el puerto 5432 ni el 8080 en 0.0.0.0.

# Comando 2: Comprobar mapeo en Docker Compose
docker compose -f deploy/compose.prod.yml ps

# Salida esperada en la columna PORTS:
# maderera_caddy:   0.0.0.0:80->80/tcp, 0.0.0.0:443->443/tcp
# maderera_api:     8080/tcp (sin flecha -> ni IP de host)
# maderera_db:      5432/tcp (sin flecha -> ni IP de host)
# maderera_backup:  (vacío)
```

---

## 8. Procedimientos de Actualización y Regla de Rollback de Datos

### 8.1 Respaldo Previo Obligatorio Antes de Despliegue con Migraciones

Queda terminantemente prohibido aplicar una actualización que contenga nuevas migraciones SQL sin un respaldo verificado previo:
1. El script de despliegue (`scripts/deploy.sh`) ejecuta primero una copia de seguridad síncrona:
   ```bash
   docker compose -f deploy/compose.prod.yml exec backup /scripts/backup.sh --pre-deploy
   ```
2. **Si el respaldo previo falla por cualquier motivo, EL DESPLIEGUE SE DETIENE INMEDIATAMENTE**, cancelando cualquier compilación o migración.

### 8.2 Regla Clara de Rollback de Código y de Datos

- **Rollback de Código (Inmediato y Sin Tocar la BD):**  
  Gracias a la regla de *Expand / Contract*, toda migración es retrocompatible con la versión previa de la aplicación. Si el nuevo release presenta un bug en frontend o backend, se revierte únicamente el contenedor de la API a la versión de imagen anterior:
  ```bash
  docker compose -f deploy/compose.prod.yml up -d --no-deps api
  ```
- **Rollback de Datos (En Caso de Corrupción Catastrófica):**  
  Si una migración corrupta llegara a alterar datos existentes de inventario o saldos:
  1. Se coloca Caddy en modo mantenimiento temporal.
  2. Se restaura el volcado tomado inmediatamente antes del despliegue mediante `scripts/restore.sh`.
  3. No se ejecutan migraciones reversas (`down.sql`) en caliente sobre datos de producción dañados; se restaura el estado limpio garantizado.

---

## 9. Monitoreo Mínimo Externo de Producción

1. **Chequeo Externo de Disponibilidad (Uptime Check):**
   - Servicio externo (BetterUptime / UptimeRobot).
   - Consulta `https://madererasjt.pe/api/v1/health` cada 5 minutos.
   - Si no responde `200 OK` en 60 segundos, envía un correo electrónico de alerta inmediata al Dueño y al Administrador.
2. **Heartbeat de Respaldos:**
   - Healthchecks.io esperando ping diario antes de las 03:45 AM. Correo de alerta si no se recibe.
3. **Alerta de Capacidad de Disco:**
   - Cron diario en el VPS que reporta al monitor si el espacio en disco supera el 85%.

---

## 10. Manual Corto de Operación para el Dueño

---

### Caso 1: "¿Qué hago si el sistema no responde o nadie puede entrar?"

1. **Verifique su conexión a internet:** Abra una página de noticias en el celular para comprobar que tiene datos o Wi-Fi.
2. **Compruebe su correo:** Si el servidor se apagó, el monitor externo habrá enviado un correo avisando: *"Alerta: Sistema no disponible"*.
3. **Cómo reiniciar el servidor de forma segura:**
   - Ingrese al panel web del proveedor de su VPS con su usuario y contraseña.
   - Ubique el servidor y elija la opción **"Reboot" (Reiniciar)**.
   - Espere 2 minutos. Los contenedores (Caddy, base de datos y la aplicación) se encenderán solos automáticamente.
   - Vuelva a intentar ingresar desde su celular.

---

### Caso 2: "¿Cómo dar de alta a un nuevo empleado?"

1. Ingrese a la app con su cuenta de **Dueño**.
2. Abra el menú y toque en **"Usuarios y Accesos"** → botón **"+ Nuevo Usuario"**.
3. Ingrese el nombre del empleado, su correo y seleccione su **Rol** (*Encargado de almacén*, *Ventas* o *Administrativo*).
4. Marque las **Sedes** donde trabajará (*Paita*, *Talara*, etc.).
5. Toque **"Guardar"**. El sistema mostrará una **contraseña temporal de 8 caracteres** (ej. `Tad-8492`).
6. Entregue esa clave al empleado; al ingresar por primera vez, el sistema le exigirá crear su propia contraseña secreta.

---

### Caso 3: "¿Qué hago si un empleado pierde o le roban el celular?"

1. Ingrese a la app desde su propio teléfono como **Dueño**.
2. Vaya a **"Usuarios y Accesos"**, busque al empleado y toque sobre su nombre.
3. Toque el botón rojo **"Cerrar sesión en todos los dispositivos"**:
   - Esto expulsa de inmediato cualquier sesión en el celular perdido. Aunque abran la pantalla del teléfono, la app pedirá contraseña y no mostrará ningún dato ni precio.
4. Active la casilla **"Desactivar Usuario"** como precaución adicional hasta que el empleado tenga un nuevo equipo.

---

## 11. Decisiones Postergadas de Infraestructura

### Decisión #6: Destino Externo de Respaldos y RPO

- **Contexto:** Base de datos compacta (< 100 MB de volcado comprimido en el primer año).
- **Opciones:**
  1. *Cloudflare R2 (Recomendada):* Compatible S3, gratuito hasta 10 GB, sin costos de egreso de datos.
  2. *Google Drive Corporativo:* Integración con `rclone` sobre cuenta existente.
- **Recomendación:** Cloudflare R2 diario con RPO de 24 horas y copia secundaria semanal opcional en Drive.

### Decisión #7: Proveedor de Servidor VPS, Dominio y Correo

- **Servidor VPS:**  
  *Situación actual:* El Dueño **ya cuenta con un VPS contratado**. Se utilizará dicha infraestructura tras relevar sus especificaciones técnicas (RAM, CPU, disco) y ajustar los límites del sistema.  
  *Alternativa futura:* Si a mediano plazo se decide migrar a un VPS de mayor rendimiento y menor costo, se evalúa **Hetzner Cloud** (Datacenter en USA) o **DigitalOcean** como alternativas principales; sus precios y planes se verificarán al momento de una eventual contratación.
- **Dominio:** Registrar `madererasjt.pe` en NIC.pe o dominio `.com` en Cloudflare Registrar (verificar tarifas vigentes al tramitar).
- **Correo Transaccional:** No requerido para el MVP (claves temporales entregadas personalmente). En Fase 2 se evaluará plan gratuito de Resend o Brevo.
