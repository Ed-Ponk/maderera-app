# Sistema de Control de Inventario y Trazabilidad — Maderera San Judas Tadeo

Monorepo del sistema de inventario y trazabilidad física para la Maderera San Judas Tadeo (sedes Paita, Chiclayo y Talara).  
Diseñado bajo el modelo de monolito modular en Go y aplicación web móvil (PWA/SPA) en Angular Standalone con Signals.

---

## 1. Requisitos Previos

Asegúrate de contar con las siguientes herramientas instaladas en tu computadora:

- **Docker y Docker Compose v2:** Para los contenedores de desarrollo y pruebas.
- **Go 1.26+:** (Versión fijada en `.go-version: 1.26.11`).
- **Node.js 20+ / 22+ y npm 10+:** (Versión fijada en `.nvmrc: 20.18.0`).
- **Make:** Para la ejecución automatizada de tareas.

---

## 2. Puesta en Marcha en una Computadora Nueva (Paso a Paso)

### Paso 1: Clonar el repositorio y configurar variables de entorno
```bash
git clone <url-del-repositorio>
cd maderera-app

# Copia la plantilla de entorno para desarrollo local
cp .env.example .env
```
> [!NOTE]
> En `.env`, las variables `DATABASE_URL` y `DATABASE_URL_MIGRATOR` pueden dejarse vacías; el backend las construye automáticamente a partir de `DB_*`, evitando discrepancias de contraseñas. Puedes validar tu archivo en cualquier momento con `make check-env`.

### Paso 2: Levantar la Base de Datos PostgreSQL 16
Inicia el contenedor de PostgreSQL 16 con la extensión `btree_gist` y los roles de usuario:
```bash
make up
```
*(Para verificar que la base de datos esté lista: `make logs`)*.

### Paso 3: Aplicar Migraciones Iniciales
Ejecuta la migración inicial de extensiones utilizando el rol con permisos DDL (`maderera_migrator`):
```bash
make migrate
```

### Paso 4: Iniciar la API Backend en Go
En una terminal, arranca el servidor HTTP (escuchando en `127.0.0.1:8080`):
```bash
make run-api
```
*Verás el mensaje:*  
`{"level":"INFO","msg":"Maderera San Judas Tadeo API lista","addr":"127.0.0.1:8080"}`.

### Paso 5: Iniciar el Frontend Angular en Modo Desarrollo
En otra terminal, instala dependencias e inicia el servidor de desarrollo de Angular (puerto `4200`):
```bash
# Primera vez: instalar dependencias
cd frontend && npm install && cd ..

# Iniciar servidor con proxy hacia la API de Go
make run-web
```

---

## 3. Comandos Útiles y Gestión de Base de Datos

### Reiniciar la Base de Datos (`make reset-db`)
> [!IMPORTANT]
> **Cambio de contraseñas en `.env`:**  
> Los scripts de `/docker-entrypoint-initdb.d/` (como la creación de roles) solo se ejecutan cuando el volumen de PostgreSQL se crea por primera vez. Si cambias contraseñas o variables en `.env`, debes reiniciar el volumen de desarrollo con:
> ```bash
> make reset-db
> ```
> Este comando ejecuta `down -v`, levanta una instancia limpia de PostgreSQL, espera a que esté saludable (`healthy`) y aplica automáticamente las migraciones (`make migrate`).

---

## 4. Seguridad de Red y Verificación de Puertos

- **En desarrollo:**
  - PostgreSQL se publica **exclusivamente en `127.0.0.1:5432`** (definido en `deploy/compose.dev.yml`).
  - La API de Go escucha **exclusivamente en `127.0.0.1:8080`** (configurable con `HTTP_HOST` y `HTTP_PORT`).
- **En producción:**
  - La base de datos PostgreSQL **nunca publica puertos al exterior** (no existe mapeo de puertos hacia el host; comunicación interna en red Docker `backend_net`).
  - Únicamente el proxy Caddy publica puertos `80` y `443`.

### Comando de Verificación de Puertos (Linux)
Para comprobar que ningún puerto esté expuesto públicamente a la red local o a internet:
```bash
ss -tlnp | grep -E ':(5432|8080)'
```
**Salida esperada en desarrollo:**  
Ambos servicios deben figurar vinculados únicamente a `127.0.0.1` (loopback):
```text
LISTEN 0 128 127.0.0.1:8080 0.0.0.0:*
LISTEN 0 128 127.0.0.1:5432 0.0.0.0:*
```
*(Bajo ninguna circunstancia debe figurar `0.0.0.0:5432` ni `:::5432`)*.

---

## 5. Cómo Verificar el Estado de Salud del Sistema

### Desde el Navegador Web
Abre en tu navegador (o emula vista de celular con F12 / 375px):
👉 **`http://localhost:4200`**

Verás la pantalla de **Estado del Sistema**:
- **Badge superior:** `Operativo` (verde).
- **Servicio API:** `OK`.
- **Base de Datos:** `Conectado`.
- **Latencia de Red:** Mostrada en milisegundos en tiempo real con botón táctil para refrescar.

> [!NOTE]
> *Aviso de evolución:* Esta pantalla es pública únicamente en la Fase 1 como comprobación de cimientos; a partir de la Fase 2 pasará a requerir autenticación/login del Dueño o Administrador.

### Desde la Terminal (cURL)
```bash
curl -i http://localhost:8080/api/v1/health
```

**Respuesta esperada (HTTP 200 OK):**
```json
{
  "status": "ok",
  "database": "ok"
}
```

---

## 6. Guía de Prueba Manual de la Fase 2 (Paso a Paso)

Sigue este procedimiento en tu máquina para comprobar de punta a punta la autenticación, seguridad y administración móvil:

### 1. Reiniciar entorno limpio
```bash
make reset-db
```
*Reinicia el contenedor `maderera_db_dev`, aplica migraciones e inicializa las sedes canónicas (`PAITA`, `CHICLAYO`, `TALARA`) y el Dueño inicial.*

### 2. Iniciar API y Frontend
- En una terminal: `make run-api`
- En otra terminal: `make run-web`

### 3. Login del Dueño Inicial y Cambio Obligatorio de Contraseña
1. Abre en tu navegador `http://localhost:4200` (con DevTools a 375 px para emular móvil).
2. Inicia sesión con el correo y contraseña inicial configurados en tu archivo `.env`:
   - Correo: el valor configurado en `$INITIAL_OWNER_EMAIL`.
   - Contraseña: el valor configurado en `$INITIAL_OWNER_PASSWORD`.
3. El sistema detecta `must_change_password: true` y te redirige a `/cambiar-clave`.
4. Ingresa una nueva contraseña que cumpla con la política (mínimo 12 caracteres, mayúscula, minúscula, número y símbolo) y guarda. Serás redirigido al panel con sesión activa en memoria.

### 4. Crear Colaborador y Obtener Clave Temporal Segura
1. Ingresa a **Usuarios** (`/usuarios`) y presiona "+ Nuevo Usuario".
2. Registra un colaborador con rol `ventas` y sede asignada `Chiclayo`.
3. El servidor genera una contraseña temporal segura con `crypto/rand` y la muestra en un modal con advertencia de un solo uso. Cópiala.

### 5. Verificar Auditoría en Base de Datos (Sin Fuga de Secretos)
Ejecuta la consulta en el contenedor `maderera_db_dev` utilizando las variables de entorno del contenedor (`DB_APP_PASSWORD`, `DB_APP_USER` y `POSTGRES_DB`):
```bash
docker exec -i maderera_db_dev sh -c 'PGPASSWORD="$DB_APP_PASSWORD" psql -U "$DB_APP_USER" -d "$POSTGRES_DB" -c "SELECT entity_type, action, old_data, new_data, created_at FROM audit_log ORDER BY created_at DESC LIMIT 1;"'
```
*Comprueba que los datos JSON de `new_data` registran la creación pero **nunca incluyen** `password_hash`, tokens ni claves temporales.*

### 6. Protección del Último Dueño
En `/usuarios`, intenta desactivar o cambiar de rol al Dueño actual (el único activo en el sistema). El sistema rechaza la operación con `409 Conflict` (`cannot_deactivate_last_owner`), impidiendo que el negocio quede sin administración.

### 7. Control de Acceso por Rol (RBAC 403)
1. Abre una ventana de incógnito en `http://localhost:4200` e inicia sesión con el usuario de `ventas` creado en el paso 4 (completando su cambio obligatorio de clave).
2. El selector de sede muestra exclusivamente la sede que tiene asignada (`Chiclayo`).
3. La interfaz oculta las opciones de **Usuarios** y **Sedes**. Si intentas navegar directamente a `/usuarios` o `/sedes`, el `roleGuard` te bloquea, y cualquier petición directa contra la API devuelve `403 Forbidden`.

### 8. Cierre de Sesión Sincronizado entre Pestañas
1. Con dos pestañas abiertas en la misma sesión, haz clic en "Cerrar sesión" en la primera pestaña.
2. La segunda pestaña se cierra de forma instantánea mediante `BroadcastChannel` sin haber transportado tokens.

---

## 7. Ejecución de Pruebas

```bash
# Ejecutar todas las pruebas (unitarias, arquitectura de dependencias e integracion)
make test

# Validar unicamente las fronteras de arquitectura (sin dependencias circulares)
make test-arch
```

Las pruebas de integración levantan automáticamente una instancia efímera y limpia de `postgres:16-alpine` mediante `testcontainers-go`, aplicando las migraciones de `goose` y validando la interacción con roles reales de producción.

---

## 8. Estructura del Monorepo

```text
.
├── backend/          # Monolito modular en Go (chi, pgx/v5, goose, testcontainers)
│   ├── cmd/api/      # Composition root (main.go)
│   ├── internal/     # Módulos de negocio (handlers -> usecases -> repositories)
│   ├── platform/     # Infraestructura transversal (config, db, errors, httpx, logging)
│   ├── db/           # Migraciones SQL embebidas y queries
│   └── tests/        # Pruebas de integración y reglas de arquitectura
├── frontend/         # SPA Angular Standalone (Signals, mobile-first, lazy loading)
│   ├── src/app/      # Core, layout y features
│   └── proxy.conf.json # Proxy de desarrollo (/api -> http://localhost:8080)
├── deploy/           # Configuraciones Docker Compose (dev y prod) y scripts postgres
├── docs/             # Especificaciones técnicas completas de la Fase 0
├── Makefile          # Automatización de tareas de desarrollo
├── .go-version       # Fijación de versión de Go (1.26.11)
├── .nvmrc            # Fijación de versión de Node.js (20.18.0)
└── .env.example      # Plantilla documentada de variables de entorno
```
