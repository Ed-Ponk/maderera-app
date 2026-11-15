# Sistema de Control de Inventario y Trazabilidad — Maderera San Judas Tadeo

Monorepo del sistema de inventario y trazabilidad física para la Maderera San Judas Tadeo (sedes Paita, Chiclayo y Talara).  
Diseñado bajo el modelo de monolito modular en Go y aplicación web móvil (PWA/SPA) en Angular Standalone con Signals.

---

## 1. Requisitos Previos

Asegúrate de contar con las siguientes herramientas instaladas en tu computadora:

- **Docker y Docker Compose v2:** Para los contenedores de desarrollo y pruebas.
- **Go 1.23+:** (Versión fijada en `.go-version: 1.23.3`).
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
En una terminal, arranca el servidor HTTP en el puerto `8080`:
```bash
make run-api
```
*Verás el mensaje:*  
`{"level":"INFO","msg":"Maderera San Judas Tadeo API lista","port":"8080"}`.

### Paso 5: Iniciar el Frontend Angular en Modo Desarrollo
En otra terminal, instala dependencias e inicia el servidor de desarrollo de Angular (puerto `4200`):
```bash
# Primera vez: instalar dependencias
cd frontend && npm install && cd ..

# Iniciar servidor con proxy hacia la API de Go
make run-web
```

---

## 3. Cómo Verificar el Estado de Salud del Sistema

### Desde el Navegador Web (Recomendado)
Abre en tu navegador (o emula vista de celular con F12 / 375px):
👉 **`http://localhost:4200`**

Verás la pantalla de **Estado del Sistema**:
- **Badge superior:** `Operativo` (verde).
- **Backend REST API:** `OK`.
- **Base de Datos:** `Conectado` (PostgreSQL 16 con `btree_gist`).
- **Latencia de Red:** Mostrada en milisegundos en tiempo real con botón táctil para refrescar.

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

## 4. Ejecución de Pruebas

```bash
# Ejecutar todas las pruebas (unitarias, arquitectura de dependencias e integracion)
make test

# Validar unicamente las fronteras de arquitectura (sin dependencias circulares)
make test-arch
```

Las pruebas de integración levantan automáticamente una instancia efímera y limpia de `postgres:16-alpine` mediante `testcontainers-go`, aplicando las migraciones de `goose` y validando la interacción con roles reales de producción.

---

## 5. Estructura del Monorepo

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
├── .go-version       # Fijación de versión de Go
├── .nvmrc            # Fijación de versión de Node.js
└── .env.example      # Plantilla documentada de variables de entorno
```
