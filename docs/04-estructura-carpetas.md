# 04 — Estructura de carpetas

**Proyecto:** sistema de inventario maderero (maderera familiar, Perú)
**Fase:** 0 — Diseño técnico
**Estado:** propuesta para aprobación
**Fuente de verdad:** `PLAN_FASES.md`, `01-analisis-y-arquitectura.md`, `02-modelo-dominio.md`, `03-estrategia-inventario.md`

---

## 1. Propósito y reglas de esta estructura

Este documento fija el árbol de carpetas del backend y del frontend, las fronteras entre módulos y las convenciones que se aplican desde la Fase 1. No contiene código de aplicación: los fragmentos son contratos de estructura y ejemplos mínimos.

Reglas vinculantes:

1. **Monorepo:** `/backend`, `/frontend`, `/deploy`, `/docs`, `/scripts` y un `Makefile` en la raíz.
2. **Monolito modular:** un solo binario de API y una sola base de datos. La modularidad se protege por paquetes, interfaces y pruebas de arquitectura, no por red.
3. **Dependencias hacia adentro:** `handlers → usecases → repositories → PostgreSQL`. El dominio no conoce HTTP, SQL ni `pgx`.
4. **`platform` no conoce negocio.** Configuración, base de datos, HTTP, errores, auth, logging, reloj y paginación son infraestructura compartida.
5. **Cada módulo es dueño de sus tablas.** Solo `inventory` escribe `stock_balances` y `movement_*`; los demás módulos le piden movimientos.
6. **La superficie pública de un módulo es `usecases` y `domain`.** `handlers` y `repositories` son privados del módulo. Ningún módulo importa los handlers o repositorios de otro.
7. **Una sola transacción por operación de negocio.** El Unit of Work vive en `platform/db` y se comparte entre módulos.
8. **Sin dependencias nuevas sin justificación.** El árbol usa lo aprobado en `PLAN_FASES.md`; las herramientas de desarrollo se limitan a las que ya trae el stack.

---

## 2. Árbol raíz del repositorio

```text
maderera-app/
├── backend/                  # API Go, migraciones, consultas sqlc y pruebas
├── frontend/                 # SPA Angular standalone
├── deploy/                   # Compose, Caddy, backups y configuración de despliegue
│   ├── compose.yml
│   ├── compose.prod.yml
│   ├── Caddyfile
│   └── backup/
├── docs/                     # Entregables de la Fase 0 y documentación operativa
├── scripts/                  # Scripts de desarrollo y verificación
├── .github/
│   └── workflows/
│       └── ci.yml
├── Makefile
├── README.md
└── .gitignore
```

---

## 3. Backend

### 3.1 Árbol completo

```text
backend/
├── cmd/
│   └── api/
│       └── main.go                    # composition root: config, pool, módulos, router
├── internal/
│   ├── identity/
│   │   ├── domain/
│   │   │   ├── user.go
│   │   │   ├── role.go
│   │   │   ├── permission.go          # permisos como código (completar_costos, ajustar_costos, etc.)
│   │   │   ├── session.go
│   │   │   └── errors.go
│   │   ├── usecases/
│   │   │   ├── login.go
│   │   │   ├── refresh.go
│   │   │   ├── logout.go
│   │   │   ├── ports.go               # interfaces de repositorio y servicios
│   │   │   └── *_test.go
│   │   ├── repositories/
│   │   │   ├── user_repository.go
│   │   │   ├── token_repository.go
│   │   │   └── sqlc/                  # generado por sqlc; privado del módulo
│   │   ├── handlers/
│   │   │   ├── auth_handler.go
│   │   │   ├── user_handler.go
│   │   │   ├── dto/
│   │   │   │   ├── auth_request.go
│   │   │   │   └── auth_response.go
│   │   │   └── routes.go
│   │   └── module.go                  # wiring del módulo
│   ├── warehouses/
│   │   ├── domain/
│   │   │   ├── warehouse.go
│   │   │   ├── scope.go
│   │   │   └── errors.go
│   │   ├── usecases/
│   │   │   ├── create_warehouse.go
│   │   │   ├── update_warehouse.go
│   │   │   ├── assign_user.go
│   │   │   ├── validate_scope.go
│   │   │   ├── ports.go
│   │   │   └── *_test.go
│   │   ├── repositories/
│   │   │   ├── warehouse_repository.go
│   │   │   ├── user_warehouse_repository.go
│   │   │   └── sqlc/
│   │   ├── handlers/
│   │   │   ├── warehouse_handler.go
│   │   │   ├── dto/
│   │   │   └── routes.go
│   │   └── module.go
│   ├── catalog/
│   │   ├── domain/
│   │   │   ├── product_type.go
│   │   │   ├── product.go
│   │   │   ├── variant.go
│   │   │   ├── price.go
│   │   │   ├── measure.go             # constante 423.776 y perfiles de medida
│   │   │   ├── canonical_key.go
│   │   │   └── errors.go
│   │   ├── usecases/
│   │   │   ├── create_product_type.go
│   │   │   ├── create_product.go
│   │   │   ├── create_variant.go
│   │   │   ├── update_variant.go
│   │   │   ├── set_price.go
│   │   │   ├── find_variant.go
│   │   │   ├── ports.go
│   │   │   └── *_test.go
│   │   ├── repositories/
│   │   │   ├── product_type_repository.go
│   │   │   ├── product_repository.go
│   │   │   ├── variant_repository.go
│   │   │   ├── price_repository.go
│   │   │   └── sqlc/
│   │   ├── handlers/
│   │   │   ├── product_type_handler.go
│   │   │   ├── product_handler.go
│   │   │   ├── variant_handler.go
│   │   │   ├── price_handler.go
│   │   │   ├── dto/
│   │   │   └── routes.go
│   │   └── module.go
│   ├── inventory/
│   │   ├── domain/
│   │   │   ├── movement.go
│   │   │   ├── movement_line.go
│   │   │   ├── cost_adjustment.go    # entidad y reglas de ajuste append-only
│   │   │   ├── stock_balance.go
│   │   │   ├── cut.go
│   │   │   ├── idempotency.go
│   │   │   ├── errors.go
│   │   │   └── *_test.go
│   │   ├── usecases/
│   │   │   ├── register_entry.go
│   │   │   ├── register_exit.go
│   │   │   ├── register_adjustment.go
│   │   │   ├── register_opening.go
│   │   │   ├── register_cut.go
│   │   │   ├── register_reversal.go
│   │   │   ├── register_transfer_dispatch.go
│   │   │   ├── register_transfer_reception.go
│   │   │   ├── complete_pending_cost.go # completa unit_cost una sola vez desde NULL
│   │   │   ├── adjust_cost.go         # corrección append-only de costo registrado
│   │   │   ├── list_pending_costs.go  # consulta de ingresos con unit_cost IS NULL
│   │   │   ├── get_stock.go
│   │   │   ├── get_kardex.go
│   │   │   ├── list_below_zero.go
│   │   │   ├── ports.go
│   │   │   └── *_test.go
│   │   ├── repositories/
│   │   │   ├── movement_repository.go
│   │   │   ├── cost_adjustment_repository.go
│   │   │   ├── stock_repository.go
│   │   │   ├── reason_repository.go
│   │   │   ├── idempotency_repository.go
│   │   │   └── sqlc/
│   │   ├── handlers/
│   │   │   ├── movement_handler.go
│   │   │   ├── cost_handler.go        # endpoints para completar y ajustar costos
│   │   │   ├── stock_handler.go
│   │   │   ├── kardex_handler.go
│   │   │   ├── dto/
│   │   │   │   ├── movement_request.go
│   │   │   │   ├── movement_response.go
│   │   │   │   ├── cost_request.go    # CompleteCostRequest, CostAdjustmentRequest
│   │   │   │   ├── cost_response.go   # CompleteCostResponse, CostAdjustmentResponse
│   │   │   │   └── stock_response.go
│   │   │   └── routes.go
│   │   └── module.go
│   ├── transfers/
│   │   ├── domain/
│   │   │   ├── transfer.go
│   │   │   ├── transfer_line.go
│   │   │   ├── difference.go
│   │   │   └── errors.go
│   │   ├── usecases/
│   │   │   ├── create_transfer.go
│   │   │   ├── receive_transfer.go
│   │   │   ├── cancel_transfer.go
│   │   │   ├── list_pending.go
│   │   │   ├── ports.go
│   │   │   └── *_test.go
│   │   ├── repositories/
│   │   │   ├── transfer_repository.go
│   │   │   └── sqlc/
│   │   ├── handlers/
│   │   │   ├── transfer_handler.go
│   │   │   ├── dto/
│   │   │   └── routes.go
│   │   └── module.go
│   ├── imports/
│   │   ├── domain/
│   │   │   ├── batch.go
│   │   │   ├── row.go
│   │   │   ├── template.go
│   │   │   └── errors.go
│   │   ├── usecases/
│   │   │   ├── validate_import.go
│   │   │   ├── confirm_import.go
│   │   │   ├── ports.go
│   │   │   └── *_test.go
│   │   ├── repositories/
│   │   │   ├── batch_repository.go
│   │   │   └── sqlc/
│   │   ├── handlers/
│   │   │   ├── import_handler.go
│   │   │   ├── dto/
│   │   │   └── routes.go
│   │   └── module.go
│   ├── notifications/
│   │   ├── domain/
│   │   │   ├── alert.go
│   │   │   ├── outbox_event.go
│   │   │   └── errors.go
│   │   ├── usecases/
│   │   │   ├── open_or_update_alert.go
│   │   │   ├── resolve_alert.go
│   │   │   ├── enqueue_outbox.go
│   │   │   ├── process_outbox.go
│   │   │   ├── list_alerts.go
│   │   │   ├── ports.go
│   │   │   └── *_test.go
│   │   ├── repositories/
│   │   │   ├── alert_repository.go
│   │   │   ├── outbox_repository.go
│   │   │   └── sqlc/
│   │   ├── handlers/
│   │   │   ├── alert_handler.go
│   │   │   ├── dto/
│   │   │   └── routes.go
│   │   └── module.go
│   └── audit/
│       ├── domain/
│       │   ├── audit_entry.go
│       │   └── errors.go
│       ├── usecases/
│       │   ├── record_audit.go
│       │   ├── ports.go               # puerto que consumen los demás módulos
│       │   └── *_test.go
│       ├── repositories/
│       │   ├── audit_repository.go
│       │   └── sqlc/
│       ├── handlers/
│       │   ├── audit_handler.go
│       │   ├── dto/
│       │   └── routes.go
│       └── module.go
├── platform/
│   ├── config/
│   │   ├── config.go                  # variables de entorno tipadas
│   │   └── validate.go
│   ├── db/
│   │   ├── pool.go                    # pgxpool
│   │   ├── uow.go                     # Unit of Work
│   │   ├── migrate.go                 # goose + migrations.FS
│   │   └── tx.go                      # alias/contrato de transacción
│   ├── httpx/
│   │   ├── server.go                  # chi, timeouts, request_id
│   │   ├── middleware/
│   │   │   ├── auth.go
│   │   │   ├── recover.go
│   │   │   ├── request_id.go
│   │   │   └── logging.go
│   │   └── response/
│   │       ├── json.go
│   │       └── error.go               # DomainError → HTTP
│   ├── errors/
│   │   ├── codes.go                   # constantes de códigos
│   │   ├── domain_error.go            # tipo DomainError
│   │   └── catalog.go                 # catálogo código → HTTP + mensaje
│   ├── auth/
│   │   ├── jwt.go
│   │   ├── password.go                # argon2id
│   │   └── claims.go
│   ├── logging/
│   │   └── slog.go
│   ├── clock/
│   │   └── lima.go                    # America/Lima ↔ UTC
│   └── pagination/
│       └── pagination.go
├── db/
│   ├── migrations/
│   │   ├── embed.go                   # //go:embed *.sql
│   │   ├── 00001_extensions.sql       # btree_gist
│   │   ├── 00002_identity.sql
│   │   ├── 00003_warehouses.sql
│   │   ├── 00004_catalog.sql
│   │   ├── 00005_inventory.sql
│   │   ├── 00006_transfers.sql
│   │   ├── 00007_imports.sql
│   │   └── 00008_notifications_audit.sql
│   └── queries/
│       ├── identity/
│       │   ├── users.sql
│       │   └── tokens.sql
│       ├── warehouses/
│       │   └── warehouses.sql
│       ├── catalog/
│       │   ├── products.sql
│       │   ├── variants.sql
│       │   └── prices.sql
│       ├── inventory/
│       │   ├── movements.sql
│       │   ├── cost_adjustments.sql   # completar costo (UPDATE único) y ajustes append-only
│       │   ├── stock.sql
│       │   ├── reasons.sql
│       │   └── idempotency.sql
│       ├── transfers/
│       │   └── transfers.sql
│       ├── imports/
│       │   └── imports.sql
│       ├── notifications/
│       │   ├── alerts.sql
│       │   └── outbox.sql
│       └── audit/
│           └── audit.sql
├── tests/
│   ├── arch/
│   │   └── imports_test.go            # regla de dependencias entre módulos
│   ├── integration/
│   │   ├── testdb/
│   │   │   ├── postgres.go            # testcontainers-go + goose (con roles migrator y app)
│   │   │   └── fixtures.go
│   │   ├── identity/
│   │   │   ├── login_rate_limiting_test.go # espera progresiva por (email+IP), proxy confiable y aislamiento
│   │   │   ├── rbac_test.go           # permisos y matriz en código
│   │   │   └── immediate_revocation_test.go # revocación instantánea en middleware y cierre global
│   │   ├── inventory/
│   │   │   ├── entry_test.go
│   │   │   ├── cost_completion_test.go # completado único, Encargado sin costo, ajustes auditados
│   │   │   ├── cost_visibility_test.go # unit_cost omitido a Ventas/Encargado en stock, kardex, transferencias y 403 en pendientes
│   │   │   ├── exit_concurrency_test.go
│   │   │   ├── idempotency_test.go
│   │   │   └── cut_test.go
│   │   ├── transfers/
│   │   │   ├── dispatch_receive_test.go
│   │   │   ├── transfer_concurrency_test.go # recepción y anulación simultáneas (lock FOR UPDATE)
│   │   │   └── deadlock_test.go
│   │   └── imports/
│   │       └── opening_test.go
│   └── fixtures/
│       ├── users.go
│       ├── warehouses.go
│       ├── variants.go
│       └── movements.go
├── sqlc.yaml
├── go.mod
└── go.sum
```

### 3.2 Capas dentro de cada módulo

| Carpeta | Responsabilidad | Puede importar | No puede importar |
| --- | --- | --- | --- |
| `domain/` | Entidades, value objects, reglas invariantes, errores de dominio, cálculos de medida. | `platform/errors`, `platform/clock`; dominio de módulos permitidos. | `handlers`, `repositories`, `pgx`, `chi`, `sqlc`. |
| `usecases/` | Orquestación, permisos, transacciones, idempotencia, llamadas a otros módulos por contrato. | `domain` propio, `repositories` propio, `platform/db`, `platform/errors`, `usecases`/`domain` de módulos permitidos. | `handlers` de cualquier módulo, `repositories` de otro módulo. |
| `repositories/` | Consultas y escrituras tipadas con `sqlc`/`pgx`. | `domain` propio, `platform/db`, su `sqlc/`. | `usecases`, `handlers`, `sqlc/` de otro módulo. |
| `handlers/` | Parseo HTTP, validación de formato, autenticación, mapeo DTO ↔ comando y error ↔ HTTP. | `usecases` propio, `dto`, `platform/httpx`, `platform/errors`. | `repositories`, `domain` con lógica de negocio, `pgx`. |

`module.go` es el único archivo que conecta las cuatro capas del módulo. `cmd/api/main.go` conecta los módulos entre sí.

### 3.3 Composición y wiring

- `cmd/api/main.go` es el **composition root**: carga configuración, crea el pool, construye el Unit of Work, instancia cada módulo con sus dependencias y monta las rutas.
- Cada módulo expone `New(deps) *Module` en `module.go`; `Module` devuelve sus handlers y, si otro módulo lo necesita, sus casos de uso públicos.
- Ningún módulo se autoinstancia ni importa el `module.go` de otro. El wiring cruzado ocurre solo en `cmd/api`.
- Los handlers no conocen repositorios. Los casos de uso no conocen `chi` ni DTOs HTTP.

### 3.4 Unit of Work

**Ubicación:** `backend/platform/db/uow.go` y `backend/platform/db/tx.go`.

Contrato:

```go
type Tx interface {
    pgx.Tx
}

type UnitOfWork interface {
    WithinTx(ctx context.Context, fn func(context.Context, Tx) error) error
}
```

Reglas:

1. El **handler** no abre transacciones. El **caso de uso de entrada** (el que recibe el request) abre una sola transacción con `uow.WithinTx`.
2. Los repositorios reciben la transacción activa. No usan el pool directamente dentro de una operación de negocio.
3. Cuando un módulo llama a otro (`transfers → inventory`, `imports → inventory`), le pasa el mismo `Tx`. El módulo llamado **no** abre una transacción anidada.
4. La interfaz pública de `inventory` para otros módulos recibe `ctx` y `db.Tx`:

```go
type MovementRegistrar interface {
    RegisterEntry(ctx context.Context, tx db.Tx, cmd EntryCommand) (MovementResult, error)
    RegisterExit(ctx context.Context, tx db.Tx, cmd ExitCommand) (MovementResult, error)
    RegisterTransferDispatch(ctx context.Context, tx db.Tx, cmd TransferDispatchCommand) (MovementResult, error)
    RegisterTransferReception(ctx context.Context, tx db.Tx, cmd TransferReceptionCommand) (MovementResult, error)
}
```

5. Si cualquier paso devuelve error, `WithinTx` hace rollback de todo: movimiento, saldo, alerta, auditoría, outbox e idempotencia.
6. El orden de bloqueo se implementa en los casos de uso de `inventory`, no en los repositorios: idempotencia → transferencia/documento original → saldos ordenados por variante y sede → alertas.
7. `inventory` no escribe `alerts` ni `outbox`: llama a los puertos transaccionales de `notifications` con el mismo `Tx`. `notifications` es dueño de ambas tablas y no conoce a `inventory`:

```go
type AlertWriter interface {
    OpenOrUpdate(ctx context.Context, tx db.Tx, cmd AlertCommand) (AlertResult, error)
    Resolve(ctx context.Context, tx db.Tx, key AlertKey) error
}

type OutboxWriter interface {
    Enqueue(ctx context.Context, tx db.Tx, event OutboxEvent) error
}
```

8. `notifications` implementa esos puertos en `notifications/usecases` y los expone en su `module.go`. El wiring de `inventory` con `notifications` ocurre solo en `cmd/api`; no hay import de `inventory` dentro de `notifications`.

### 3.5 Constante 423.776

**Ubicación:** `backend/internal/catalog/domain/measure.go`.

- Es la única definición del factor en todo el sistema. No se repite en SQL, handlers, frontend ni scripts.
- Se representa con racionales exactos (`math/big.Rat`) o `pgtype.Numeric`; nunca con `float64`.
- `inventory` la consume desde `catalog/domain` para calcular volumen y merma de corte.
- El frontend **no** calcula la constante: muestra los valores derivados que devuelve la API.

Contrato mínimo:

```go
const (
    boardFootToCubicMeterNumerator   = 423776
    boardFootToCubicMeterDenominator = 1000
)

func BoardFootToCubicMeter() *big.Rat
func BoardFeetToCubicMeters(boardFeet *big.Rat) *big.Rat
func CubicMetersToBoardFeet(cubicMeters *big.Rat) *big.Rat
func PricePerCubicMeterFromBoardFoot(pricePerBoardFoot *big.Rat) *big.Rat
```

Las dos direcciones se prueban por separado en `measure_test.go`: volumen (`÷`) y precio (`×`).

### 3.6 Catálogo de errores de dominio

**Ubicación:** `backend/platform/errors/`.

- `codes.go`: constantes de todos los códigos (`insufficient_stock`, `opening_already_exists`, `cut_volume_exceeded`, `unit_cost_not_allowed`, `cost_already_completed`, `cost_completion_forbidden`, `cost_adjustment_forbidden`, `cost_not_completable`, etc.).
- `domain_error.go`: tipo `DomainError` con `Code`, `HTTPStatus`, `Message`, `Details` y `Cause`.
- `catalog.go`: mapa único código → estado HTTP + mensaje base en español.
- `platform/httpx/response/error.go`: serializa el envelope uniforme y agrega `request_id`.

Reglas:

1. El dominio y los casos de uso devuelven `*apperrors.DomainError`; no devuelven strings sueltos.
2. El handler no inventa mensajes ni códigos: usa el catálogo.
3. El frontend decide por `code`; el `message` es solo para mostrar.
4. Los errores internos se registran con `slog` y se devuelven como `internal_error` sin filtrar SQL, stack ni detalles.
5. El catálogo es la fuente de verdad; el frontend mantiene solo un mapa de comportamiento por código en `core/error/error-codes.ts`, no duplica mensajes.

### 3.7 sqlc y migraciones

- **Migraciones:** `backend/db/migrations`, versionadas con `goose` y embebidas con `embed.FS` desde `db/migrations/embed.go` (`//go:embed *.sql`). La primera migración crea `btree_gist`. `platform/db/migrate.go` consume `migrations.FS`; no se usa `//go:embed` con rutas `..`, que no están permitidas.
- **Consultas:** una carpeta por módulo en `backend/db/queries/<módulo>/`. Cada módulo tiene sus propias consultas; no hay un paquete SQL compartido que permita leer tablas ajenas.
- **Generación:** `backend/sqlc.yaml` declara un bloque `sql` por módulo y genera en `internal/<módulo>/repositories/sqlc/`. Así el código generado de un módulo no es importable por otro.
- **Tipos:** `numeric` se mapea a `pgtype.Numeric`; UUID a `pgtype.UUID`; nunca `float64`. Las fechas usan `timestamptz`.
- **Versión de PostgreSQL:** PostgreSQL 15+ es el mínimo por `NULLS NOT DISTINCT`. Compose y `testcontainers-go` fijan `postgres:16`, que incluye `btree_gist`.

Ejemplo de configuración:

```yaml
version: "2"

sql:
  - name: inventory
    schema: db/migrations
    queries: db/queries/inventory
    gen:
      go:
        package: inventorydb
        out: internal/inventory/repositories/sqlc
        sql_package: pgx/v5
        emit_json_tags: false
        emit_prepared_queries: true
```

### 3.8 Pruebas del backend

| Tipo | Ubicación | Qué prueba | Herramienta |
| --- | --- | --- | --- |
| Dominio | `internal/<módulo>/domain/*_test.go` | Medidas, claves canónicas, reglas de corte, errores. | `testing`, `big.Rat` |
| Casos de uso | `internal/<módulo>/usecases/*_test.go` | Permisos, idempotencia, orden de llamadas, transacciones, errores. | `testing` + fakes de los puertos |
| Repositorios | `tests/integration/<módulo>/*_test.go` | SQL real, constraints, locks, conciliación, deadlocks. | `testcontainers-go` + `postgres:16` + `goose` |
| Handlers | `internal/<módulo>/handlers/*_test.go` | DTOs, envelope de error, códigos HTTP, `request_id`. | `httptest` |
| Confidencialidad | `tests/integration/inventory/cost_visibility_test.go` | `unit_cost` omitido a Ventas/Encargado en stock, kardex, transferencias y `403` en pendientes. | `testcontainers-go` + `httptest` |
| Arquitectura | `tests/arch/imports_test.go` | Imports prohibidos y ciclos entre módulos. | `go/parser`, `go/ast` |
| Concurrencia | `tests/integration/inventory/*_test.go` | Dos salidas simultáneas, corte simultáneo, idempotencia concurrente. | `testcontainers-go`, `-race` |

Convenciones:

- Nombres `TestX_Behavior` y subtests con `t.Run`.
- Cada prueba de integración crea su base/schema con `testcontainers-go`, aplica migraciones y limpia con `t.Cleanup`.
- Los fixtures viven en `tests/fixtures`; no se comparten estados mutables entre pruebas.
- No se usa `float64` para montos ni medidas en ninguna prueba.
- Las pruebas de concurrencia se repiten (por ejemplo 20 veces) para detectar deadlocks intermitentes.

---

## 4. Regla de dependencias y cómo se hace cumplir

### 4.1 Matriz de dependencias permitidas

La regla del `01` se traduce en esta matriz. Una celda vacía significa que el import está prohibido.

| Módulo | Puede importar `platform` | Puede importar otros módulos (solo `usecases`/`domain`) | No puede importar |
| --- | --- | --- | --- |
| `identity` | Sí | — | Cualquier módulo de negocio. |
| `warehouses` | Sí | `identity` | `catalog`, `inventory`, `transfers`, `imports`, `notifications`. |
| `catalog` | Sí | `identity`, `warehouses` | `inventory`, `transfers`, `imports`, `notifications`. |
| `inventory` | Sí | `identity`, `warehouses`, `catalog`, `notifications` | `transfers`, `imports`. |
| `transfers` | Sí | `identity`, `warehouses`, `catalog`, `inventory` | `imports`, `notifications`. |
| `imports` | Sí | `identity`, `warehouses`, `catalog`, `inventory` | `transfers`, `notifications`. |
| `notifications` | Sí | `identity`, `warehouses` | `inventory`, `transfers`, `imports`. |
| `audit` | Sí | — | Cualquier módulo de negocio. |

Todos los módulos de negocio pueden importar el **puerto** de auditoría (`audit/usecases`) y el catálogo de errores (`platform/errors`). `audit` no importa a nadie.

### 4.2 Reglas de importación

1. `platform` no importa `internal/<módulo>`.
2. `identity` no importa módulos de negocio.
3. Un módulo solo importa su propio subárbol, `platform` y los módulos permitidos por la matriz.
4. De otro módulo solo se puede importar `<módulo>/usecases` o `<módulo>/domain`. Nunca `<módulo>/handlers`, `<módulo>/repositories` ni `<módulo>/repositories/sqlc`.
5. No se permiten ciclos. La matriz es un DAG.
6. `cmd/api` y `tests` están exentos: son composition root y verificación.
7. `inventory` es el único que importa las consultas de escritura de stock; los demás módulos usan su interfaz de casos de uso.

### 4.3 Test de arquitectura del backend

**Ubicación:** `backend/tests/arch/imports_test.go`.

Implementación con la biblioteca estándar (`go/parser`, `go/ast`, `go/token`, `path/filepath`), sin dependencias nuevas:

1. Recorre `backend/internal` y `backend/platform`.
2. Extrae todos los imports de cada archivo `.go`.
3. Normaliza el path al módulo lógico (`identity`, `warehouses`, etc.).
4. Aplica la matriz y falla con un mensaje que incluye archivo, import y regla violada.
5. Verifica que `platform` no importe negocio y que no existan ciclos.

Esqueleto:

```go
func TestModuleDependencies(t *testing.T) {
    allowed := map[string]map[string]bool{
        "identity":    {"platform": true, "audit": true},
        "warehouses":  {"platform": true, "identity": true, "audit": true},
        "catalog":     {"platform": true, "identity": true, "warehouses": true, "audit": true},
        "inventory":   {"platform": true, "identity": true, "warehouses": true, "catalog": true, "notifications": true, "audit": true},
        "transfers":   {"platform": true, "identity": true, "warehouses": true, "catalog": true, "inventory": true, "audit": true},
        "imports":     {"platform": true, "identity": true, "warehouses": true, "catalog": true, "inventory": true, "audit": true},
        "notifications": {"platform": true, "identity": true, "warehouses": true, "audit": true},
        "audit":       {"platform": true},
    }

    for _, file := range goFiles(t, "internal", "platform") {
        for _, imp := range importsOf(t, file) {
            assertImportAllowed(t, file, imp, allowed)
        }
    }
}
```

Reglas adicionales que el test debe verificar:

- Un import de `internal/<otro>/handlers`, `repositories` o `repositories/sqlc` desde fuera de `<otro>` falla.
- Un import de `internal/<otro>/usecases` o `domain` solo se permite si `<otro>` está en la matriz.
- `platform` es un caso especial: solo puede importar `platform` y la biblioteca estándar; cualquier `internal/` falla.
- El grafo resultante no tiene ciclos.

Se ejecuta en CI con `go test ./tests/arch` y en local con `make arch`.

### 4.4 Verificación de fronteras en el frontend

**Ubicación:** `frontend/scripts/check-import-boundaries.mjs`.

No se agrega una dependencia nueva: el script usa el compilador de TypeScript que ya instala Angular (`typescript`) para leer los `import` de cada archivo.

Reglas:

1. `features/<feature>` solo puede importar `core`, `shared` y su propio subárbol. No puede importar otra feature ni `layout`.
2. `core` no puede importar `features` ni `layout`.
3. `shared` no puede importar `core` ni `features`; es presentacional puro.
4. `layout` puede importar `core` y `shared`; no importa componentes internos de una feature.
5. Los imports relativos que escapan de la feature (`../../features/otra`) se rechazan; se usan los alias `@core`, `@shared`, `@features/*`.
6. El script se ejecuta con `npm run lint:boundaries` y en CI.

Ejemplo de regla:

```text
features/inventory/**  →  @core/**, @shared/**, @features/inventory/**
features/**            →  NO  features/otra/**
core/**                →  NO  features/**, NO layout/**
shared/**              →  NO  core/**, NO features/**
```

---

## 5. Frontend

### 5.1 Árbol completo

```text
frontend/
├── src/
│   ├── app/
│   │   ├── app.config.ts
│   │   ├── app.routes.ts
│   │   ├── app.component.ts
│   │   ├── core/
│   │   │   ├── auth/
│   │   │   │   ├── auth.service.ts
│   │   │   │   ├── session.store.ts
│   │   │   │   └── auth.model.ts
│   │   │   ├── http/
│   │   │   │   ├── api-base.service.ts
│   │   │   │   └── idempotency.service.ts
│   │   │   ├── guards/
│   │   │   │   ├── auth.guard.ts
│   │   │   │   ├── role.guard.ts
│   │   │   │   └── warehouse-scope.guard.ts
│   │   │   ├── interceptors/
│   │   │   │   ├── auth.interceptor.ts
│   │   │   │   ├── error.interceptor.ts
│   │   │   │   └── request-id.interceptor.ts
│   │   │   ├── error/
│   │   │   │   ├── domain-error.model.ts
│   │   │   │   ├── error-handler.service.ts
│   │   │   │   └── error-codes.ts
│   │   │   ├── config/
│   │   │   │   └── app-config.ts
│   │   │   └── stores/
│   │   │       ├── active-warehouse.store.ts
│   │   │       ├── alerts.store.ts
│   │   │       └── ui.store.ts
│   │   ├── shared/
│   │   │   ├── ui/
│   │   │   │   ├── app-button/
│   │   │   │   ├── app-input/
│   │   │   │   ├── app-select/
│   │   │   │   ├── app-bottom-sheet/
│   │   │   │   ├── app-toast/
│   │   │   │   ├── app-empty-state/
│   │   │   │   └── app-skeleton/
│   │   │   ├── directives/
│   │   │   ├── pipes/
│   │   │   │   ├── decimal-string.pipe.ts
│   │   │   │   └── lima-date.pipe.ts
│   │   │   └── utils/
│   │   │       └── signals.ts
│   │   ├── layout/
│   │   │   ├── shell/
│   │   │   │   └── shell.component.ts
│   │   │   ├── header/
│   │   │   │   └── app-header.component.ts
│   │   │   └── bottom-nav/
│   │   │       └── bottom-nav.component.ts
│   │   └── features/
│   │       ├── auth/
│   │       │   ├── data-access/
│   │       │   │   └── auth.api.ts
│   │       │   ├── state/
│   │       │   │   └── login.store.ts
│   │       │   ├── ui/
│   │       │   │   └── login-page/
│   │       │   └── auth.routes.ts
│   │       ├── dashboard/
│   │       │   ├── data-access/
│   │       │   │   ├── dashboard.api.ts
│   │       │   │   └── dashboard.models.ts
│   │       │   ├── state/
│   │       │   │   └── dashboard.store.ts
│   │       │   ├── ui/
│   │       │   │   └── dashboard-page/
│   │       │   └── dashboard.routes.ts
│   │       ├── catalog/
│   │       │   ├── data-access/
│   │       │   │   ├── catalog.api.ts
│   │       │   │   └── catalog.models.ts
│   │       │   ├── state/
│   │       │   │   ├── product-types.store.ts
│   │       │   │   ├── products.store.ts
│   │       │   │   └── variants.store.ts
│   │       │   ├── ui/
│   │       │   │   ├── product-type-list-page/
│   │       │   │   ├── product-type-form-page/
│   │       │   │   ├── attribute-definition-page/
│   │       │   │   ├── product-list-page/
│   │       │   │   ├── product-form-page/
│   │       │   │   ├── variant-list-page/
│   │       │   │   └── variant-form-page/
│   │       │   └── catalog.routes.ts
│   │       ├── warehouses/
│   │       │   ├── data-access/
│   │       │   │   ├── warehouses.api.ts
│   │       │   │   └── warehouses.models.ts
│   │       │   ├── state/
│   │       │   │   └── warehouses.store.ts
│   │       │   ├── ui/
│   │       │   │   ├── warehouse-list-page/
│   │       │   │   ├── warehouse-form-page/
│   │       │   │   └── user-warehouse-assignment-page/
│   │       │   └── warehouses.routes.ts
│   │       ├── users/
│   │       │   ├── data-access/
│   │       │   │   ├── users.api.ts
│   │       │   │   └── users.models.ts
│   │       │   ├── state/
│   │       │   │   └── users.store.ts
│   │       │   ├── ui/
│   │       │   │   ├── user-list-page/
│   │       │   │   └── user-form-page/
│   │       │   └── users.routes.ts
│   │       ├── inventory/
│   │       │   ├── data-access/
│   │       │   │   ├── inventory.api.ts
│   │       │   │   └── inventory.models.ts
│   │       │   ├── state/
│   │       │   │   ├── stock.store.ts
│   │       │   │   ├── entry.store.ts
│   │       │   │   ├── exit.store.ts
│   │       │   │   ├── cut.store.ts
│   │       │   │   ├── cost-pending.store.ts
│   │       │   │   └── kardex.store.ts
│   │       │   ├── ui/
│   │       │   │   ├── stock-page/
│   │       │   │   ├── entry-page/
│   │       │   │   ├── entry-form/
│   │       │   │   ├── entry-line-card/
│   │       │   │   ├── exit-page/
│   │       │   │   ├── exit-form/
│   │       │   │   ├── exit-line-card/
│   │       │   │   ├── adjustment-page/
│   │       │   │   ├── cut-page/
│   │       │   │   ├── cost-pending-page/
│   │       │   │   └── kardex-page/
│   │       │   └── inventory.routes.ts
│   │       ├── transfers/
│   │       │   ├── data-access/
│   │       │   │   ├── transfers.api.ts
│   │       │   │   └── transfers.models.ts
│   │       │   ├── state/
│   │       │   │   ├── pending.store.ts
│   │       │   │   └── receive.store.ts
│   │       │   ├── ui/
│   │       │   │   ├── transfer-create-page/
│   │       │   │   ├── pending-receipts-page/
│   │       │   │   ├── receive-page/
│   │       │   │   └── receive-line-card/
│   │       │   └── transfers.routes.ts
│   │       ├── imports/
│   │       │   ├── data-access/
│   │       │   │   ├── imports.api.ts
│   │       │   │   └── imports.models.ts
│   │       │   ├── state/
│   │       │   │   └── imports.store.ts
│   │       │   ├── ui/
│   │       │   │   ├── import-upload-page/
│   │       │   │   ├── import-preview-page/
│   │       │   │   └── import-result-page/
│   │       │   └── imports.routes.ts
│   │       ├── alerts/
│   │       │   ├── data-access/
│   │       │   │   ├── alerts.api.ts
│   │       │   │   └── alerts.models.ts
│   │       │   ├── state/
│   │       │   │   └── alerts.store.ts
│   │       │   ├── ui/
│   │       │   │   └── alert-list-page/
│   │       │   └── alerts.routes.ts
│   │       └── audit/
│   │           ├── data-access/
│   │           │   ├── audit.api.ts
│   │           │   └── audit.models.ts
│   │           ├── state/
│   │           │   └── audit.store.ts
│   │           ├── ui/
│   │           │   └── audit-log-page/
│   │           └── audit.routes.ts
│   ├── assets/
│   ├── environments/
│   │   ├── environment.ts
│   │   └── environment.prod.ts
│   ├── styles/
│   │   ├── _tokens.scss
│   │   ├── _mixins.scss
│   │   └── styles.scss
│   └── main.ts
├── scripts/
│   └── check-import-boundaries.mjs
├── angular.json
├── package.json
├── tsconfig.json
├── tsconfig.app.json
└── tsconfig.spec.json
```

### 5.2 Capas del frontend

| Carpeta | Responsabilidad | Regla |
| --- | --- | --- |
| `core/` | Servicios singleton, sesión, HTTP, guards, interceptores, errores, configuración y stores globales. | No importa `features` ni `layout`. |
| `shared/` | Componentes presentacionales, pipes, directivas y utilidades sin estado de negocio. | No importa `core` ni `features`. |
| `layout/` | Shell, header y navegación inferior. | Solo `core` y `shared`. |
| `features/<feature>/data-access/` | Servicios HTTP y DTOs de la feature. | Solo `core/http` y sus modelos. |
| `features/<feature>/state/` | Stores con Signals y lógica de presentación. | Solo su `data-access`, `core` y `shared`. |
| `features/<feature>/ui/` | Páginas y componentes de la feature. | Solo su `state`, `data-access`, `shared` y `core`. |
| `features/<feature>/<feature>.routes.ts` | Rutas lazy de la feature. | No importa otras features. |

Cada feature se carga con lazy loading desde `app.routes.ts`:

```ts
{
  path: 'inventario',
  loadChildren: () => import('./features/inventory/inventory.routes').then(m => m.INVENTORY_ROUTES)
}
```

Las páginas críticas también pueden usar `loadComponent` para reducir el bundle inicial. No se importan componentes de una feature desde otra.

### 5.3 Patrón de estado con Signals

Reglas:

1. **Un store por caso de uso o pantalla**, no un store global gigante.
2. El estado es privado y mutable solo dentro del store: `private readonly state = signal<State>(initialState)`.
3. La vista consume `computed` y señales de solo lectura: `readonly lines = computed(() => this.state().lines)`.
4. Los métodos del store son la única vía de cambio: `addLine`, `removeLine`, `submit`, `reset`.
5. `effect` se usa solo para efectos secundarios reales (por ejemplo, persistir la sede activa); no para derivar estado.
6. RxJS se usa para HTTP y flujos asíncronos; al recibir la respuesta se actualiza el store con `set`/`update`.
7. No se mutan objetos del estado: se reemplazan con spread o un helper `patchState`.
8. Los stores globales (`SessionStore`, `ActiveWarehouseStore`, `AlertsStore`) viven en `core`; los de pantalla en `features/<feature>/state`.

Ejemplo:

```ts
type EntryState = {
  warehouseId: string | null;
  lines: EntryLine[];
  status: 'idle' | 'saving' | 'success' | 'error';
  error: DomainError | null;
};

@Injectable()
export class EntryStore {
  private readonly state = signal<EntryState>({
    warehouseId: null,
    lines: [],
    status: 'idle',
    error: null,
  });

  readonly lines = computed(() => this.state().lines);
  readonly canSubmit = computed(() => this.state().lines.length > 0 && this.state().status !== 'saving');

  addLine(line: EntryLine): void {
    this.state.update(s => ({ ...s, lines: [...s.lines, line] }));
  }

  removeLine(index: number): void {
    this.state.update(s => ({ ...s, lines: s.lines.filter((_, i) => i !== index) }));
  }

  reset(): void {
    this.state.set({ warehouseId: null, lines: [], status: 'idle', error: null });
  }
}
```

### 5.4 HTTP, DTOs y manejo de errores

- **DTOs:** viven en `data-access/*.models.ts`; son interfaces `readonly`, sin clases y sin lógica.
- **Decimales:** la API envía montos y medidas como `string`. El frontend los conserva como `string` para mostrar y enviar; no usa `parseFloat` para almacenar. Para operar, usa el valor que devuelve la API o un helper de presentación.
- **Fechas:** ISO-8601 UTC; se muestran en `America/Lima` con `LimaDatePipe` o `DatePipe` con timezone. Las fechas de negocio (`yyyy-MM-dd`) no se convierten a `Date` para evitar corrimientos.
- **Nombres:** `CreateEntryRequest`, `EntryResponse`, `EntryLineRequest`, `EntryLineResponse`. No se reutilizan modelos de base de datos ni entidades de dominio como DTOs.
- **Idempotencia:** `IdempotencyService` genera `crypto.randomUUID()` al abrir el formulario. El store conserva la clave mientras el formulario no cambie para reintentos por falla de red; si la petición tiene éxito se genera una clave nueva. **Si el usuario modifica cualquier campo del formulario tras un error, el store renueva automáticamente la clave**, evitando enviar payloads distintos con la misma clave. Si el backend recibe la misma clave con distinto `request_hash`, rechaza con `409 idempotency_key_reused`.
- **Error envelope:** el interceptor lee `{ error: { code, message, details, request_id } }`, construye `DomainError` y lo entrega al `ErrorHandlerService`.
- **Formularios:** `details[].field` se mapea a controles reactivos; el `issue` se traduce con un mapa de UI. El texto visible es `message`.
- **Errores especiales:**
  - `insufficient_stock`: modal con producto, sede, disponible y solicitado; acciones “Ver stock” y “Corregir cantidad”.
  - `negative_stock_forbidden`: modal de advertencia: “Tu rol no tiene permiso para registrar salidas que dejen el stock en negativo. Solicita a Ventas o a un Administrador registrar esta salida.”
  - `observation_required`: enfoca el campo de observación de la línea.
  - `opening_already_exists`: explica que la variante ya fue abierta y ofrece “Ir a ajuste” o “Ir a ingreso”.
  - `cost_already_completed`: refresca la línea y ofrece “Ajustar costo” si el rol tiene `ajustar_costos`.
  - `cost_completion_forbidden` / `cost_adjustment_forbidden`: oculta la acción y explica el permiso faltante.
  - `cost_not_completable`: indica que la línea no es un ingreso pendiente y no ofrece la acción.
  - `unit_cost_not_allowed`: error de formulario; el campo no existe en la UI del Encargado.
  - `concurrent_conflict`: botón “Reintentar” con la misma `Idempotency-Key`.
  - `idempotency_key_reused`: recarga la operación y genera una clave nueva.
  - `unauthenticated`: el interceptor de auth intenta refresh una vez; si falla, cierra sesión y redirige al login.

### 5.5 Guards e interceptores

| Elemento | Archivo | Función |
| --- | --- | --- |
| `authGuard` | `core/guards/auth.guard.ts` | Redirige al login si no hay sesión. |
| `roleGuard` | `core/guards/role.guard.ts` | Oculta rutas por rol; es UX, no seguridad. |
| `warehouseScopeGuard` | `core/guards/warehouse-scope.guard.ts` | Impide abrir una sede fuera del alcance en la UI. |
| `authInterceptor` | `core/interceptors/auth.interceptor.ts` | Adjunta el access token y renueva en 401 una sola vez. |
| `errorInterceptor` | `core/interceptors/error.interceptor.ts` | Normaliza errores, muestra toast y propaga `DomainError`. |
| `requestIdInterceptor` | `core/interceptors/request-id.interceptor.ts` | Adjunta/lee `X-Request-Id` para soporte. |

Los guards **no** sustituyen la autorización del backend. Si el backend devuelve `403`, la UI muestra el error y no inventa datos.

### 5.6 Convenciones y pruebas del frontend

- Archivos en `kebab-case`; clases en `PascalCase`; miembros en `camelCase`.
- Componentes standalone; sin `NgModules` salvo que una dependencia lo exija.
- Signals sin sufijo `$`; observables con sufijo `$`.
- Stores `XStore`; servicios `XService`; DTOs `XRequest`/`XResponse`; rutas `X_ROUTES`.
- Componentes presentacionales reciben `input()` y emiten `output()`; no inyectan servicios de datos.
- Pruebas de stores como clases puras; pruebas de componentes con `TestBed`; HTTP con `provideHttpClientTesting` y `HttpTestingController`.
- No se agrega un framework E2E en el MVP. Los flujos críticos se cubren con pruebas de integración del backend y pruebas de componente/store del frontend.

---

## 6. Pantallas mobile-first

### 6.1 Ingreso

**Ruta:** `/inventario/ingresos/nuevo` (lazy).
**Feature:** `features/inventory/ui/entry-page/`.

Estructura:

```text
entry-page
├── header: volver, “Nuevo ingreso”, sede activa
├── form
│   ├── proveedor (texto opcional)
│   ├── fecha de negocio (hoy en Lima, editable si el permiso lo permite)
│   ├── entry-line-card × N
│   │   ├── buscador de variante (bottom sheet)
│   │   ├── cantidad (stepper + input numérico)
│   │   ├── costo unitario (obligatorio para Dueño/Administrativo; oculto para Encargado)
│   │   └── subtotal derivado (solo lectura)
│   └── “Agregar línea”
└── sticky footer: “N líneas” + “Registrar ingreso”
```

Flujo:

1. El usuario elige la sede activa y busca la variante en un bottom sheet con búsqueda por nombre, código o clave canónica.
2. Cada línea se edita en una tarjeta; no hay tabla horizontal.
3. El costo unitario para Dueño/Administrativo está **PENDIENTE DE DECISIÓN DEL DUEÑO** (en evaluación si será obligatorio o admitirá carga opcional/diferida; en la Entrega 4B es opcional en backend). El Encargado no ve el campo, no lo envía y no recibe `unit_cost` en la respuesta (si lo envía, rechazo total con `422 unit_cost_not_allowed`); la línea se muestra con `cost_pending = true`. Dueño/Administrativo ven la lista de costos pendientes y completan el costo una sola vez (ver §10.8).
4. Al enviar, se muestra un bottom sheet de confirmación con el resumen y el efecto esperado.
5. Se envía con `Idempotency-Key`; el botón se deshabilita mientras `status === 'saving'`.
6. Si hay error de validación, se mapea a la línea/campo y se conserva todo lo digitado.
7. Al confirmar, se muestra el documento creado y se ofrece “Ver kardex” o “Registrar otro”.

Mobile-first: una columna, tarjetas, botones de al menos 44 px, teclado numérico, footer fijo con `safe-area-inset-bottom`, skeletons al buscar variantes.

### 6.2 Salida

**Ruta:** `/inventario/salidas/nueva` (lazy).
**Feature:** `features/inventory/ui/exit-page/`.

Estructura:

```text
exit-page
├── header: volver, “Nueva salida”, sede activa
├── form
│   ├── motivo (select obligatorio)
│   ├── referencia libre (cliente o guía, opcional)
│   ├── exit-line-card × N
│   │   ├── variante + stock disponible
│   │   ├── cantidad
│   │   ├── saldo después (derivado)
│   │   └── observación (si el saldo quedaría negativo)
│   └── “Agregar línea”
└── sticky footer: “Registrar salida”
```

Flujo:

1. El motivo es obligatorio; se listan solo motivos `kind = 'salida'` activos.
2. Cada línea muestra el stock disponible de la sede y una advertencia si la cantidad solicitada lo supera.
3. Si la sede permite stock negativo y la línea quedaría `< 0`, aparece el campo de observación; el backend vuelve a validar.
4. La confirmación muestra el saldo después por línea.
5. `insufficient_stock` abre un modal con disponible/solicitado y acciones para corregir o ver stock.
6. `observation_required` enfoca la observación de la línea afectada.
7. Se usa la misma `Idempotency-Key` en reintentos por `concurrent_conflict`.

### 6.3 Recepción de transferencia

**Rutas:** `/transferencias/pendientes` y `/transferencias/recibir/:id` (lazy).
**Feature:** `features/transfers/ui/pending-receipts-page/` y `receive-page/`.

Estructura:

```text
pending-receipts-page
├── header: “Por recibir”, sede destino
├── lista de tarjetas: código, origen, fecha, líneas, estado
└── acción “Recibir”

receive-page
├── header: código de transferencia, origen, fecha
├── receive-line-card × N
│   ├── variante
│   ├── cantidad despachada (solo lectura)
│   ├── cantidad recibida (input, default = despachada)
│   ├── diferencia (derivada)
│   ├── motivo de diferencia (faltante/dañado) si recibida < despachada
│   ├── observación
│   └── costo unitario (solo lectura; oculto sin permiso de costos)
└── sticky footer: “Recibir”
```

Flujo:

1. La bandeja muestra solo transferencias `despachada` de la sede destino.
2. La cantidad recibida se inicializa con la despachada; el usuario la reduce si falta o está dañada.
3. Si `recibida < despachada`, el motivo y la observación son obligatorios.
4. El costo se hereda del despacho y es de solo lectura; nunca se digita en la recepción. Si el rol no tiene permiso, no se muestra.
5. Si todas las cantidades quedan en 0, se muestra una confirmación explícita: la transferencia se recibirá sin ingresar stock y se registrarán las diferencias.
6. Al confirmar, se envía con `Idempotency-Key` y se muestra el resumen de lo recibido y las diferencias.
7. Si la transferencia ya fue recibida o anulada, se muestra `invalid_transition` y se refresca la bandeja.

### 6.4 Costos pendientes

**Ruta:** `/inventario/costos-pendientes` (lazy).
**Feature:** `features/inventory/ui/cost-pending-page/`.

Estructura:

```text
cost-pending-page
├── header: “Costos pendientes”, sede activa
├── filtros: sede, fecha, proveedor
├── lista de tarjetas
│   ├── producto, variante y clave canónica
│   ├── sede, fecha y proveedor
│   ├── cantidad y “Costo pendiente”
│   └── acción “Completar costo”
└── bottom sheet de completado
    ├── costo unitario (input decimal)
    ├── resumen de la línea
    └── “Guardar costo”
```

Flujo:

1. Solo Dueño/Administrativo con `completar_costos` acceden. El Administrativo solo opera y visualiza líneas de sedes asignadas en sus `user_warehouses` (el backend rechaza intentos con `403 warehouse_out_of_scope`). El Dueño accede a todas las sedes.
2. La lista consulta estrictamente líneas con `document_type = 'ingreso' AND unit_cost IS NULL AND direction = 'entrada' AND source_entry_line_id IS NULL`; cada tarjeta muestra `cost_pending = true`. Ajustes, cortes, aperturas y recepciones de transferencia nunca aparecen.
3. “Completar costo” abre un bottom sheet; el costo es obligatorio y se envía una sola vez. El botón se deshabilita mientras `status === 'saving'`.
4. Si otro usuario completó primero, `cost_already_completed` refresca la línea y la saca de la lista.
5. Tras completar, la tarjeta muestra “Costo registrado” y, si el rol tiene `ajustar_costos`, la acción “Ajustar costo”.
6. El ajuste pide costo nuevo, motivo y observación; no cambia stock, se guarda como fila append-only y se audita. La UI refresca el costo efectivo.
7. El Encargado no ve esta ruta ni recibe `unit_cost` en ninguna lista; un acceso directo recibe `403 cost_completion_forbidden`.

### 6.5 Reglas comunes de UI y Búsqueda Rápida de Variantes

- **Búsqueda rápida de variantes (hasta 5 000 variantes por sede en 1 a 3 toques):**
  - **1 toque (Variantes frecuentes/recientes):** al abrir el bottom sheet de selección, la parte superior muestra una fila de chips con las *5 variantes recientes* del usuario y una lista corta con las *5 variantes más frecuentes* de la sede activa. Seleccionar una de ellas toma exactamente **1 toque**.
  - **2 toques (Filtros por facetas):** chips horizontales de selección rápida por Tipo (cargados dinámicamente desde `product_types`: `Tablón`, `Triplay` en el catálogo inicial) y Medidas (Espesor: `1"`, `2"`; Ancho: `6"`, `8"`; Largo: `8'`, `10'`, `12'`). Tocar un chip de tipo y una medida reduce el universo de 5k a menos de 10 opciones legibles.
  - **2 a 3 toques (Búsqueda predictiva con debounce):** input con `autofocus` y debounce de 300 ms que busca en memoria sobre catálogo precargado o API rápida. Soporta fragmentos de clave o nombre comercial (p. ej. `"torn 2x8 10"`). La lista filtra instantáneamente (<50 ms en local).
- **Mobile-first real:** diseñar a 360 px de ancho; una columna; sin tablas horizontales en las pantallas críticas.
- **Toques:** objetivos de al menos 44 × 44 px; acciones primarias en footer fijo.
- **Entrada numérica:** `inputmode="numeric"` para cantidades enteras y `inputmode="decimal"` para costos; validación inmediata sin bloquear el teclado.
- **Bottom sheets** para búsqueda de variantes, confirmaciones y selectores; con foco atrapado y cierre por gesto/ESC.
- **Estados:** skeleton al cargar, vacío con acción, error con reintento, éxito con siguiente paso.
- **Sin actualizaciones optimistas de stock:** el saldo se muestra después de la respuesta del servidor.
- **Confirmaciones:** toda operación que cambia stock muestra un resumen antes de enviar.
- **Accesibilidad:** labels asociados, `aria-live` para errores, contraste suficiente, navegación por teclado.
- **Textos:** español (Perú), mensajes claros y sin jerga técnica.

---

## 7. Convenciones transversales

### 7.1 Nombres de backend y SQL

| Elemento | Convención | Ejemplo |
| --- | --- | --- |
| Paquete Go | minúsculas, una palabra | `inventory`, `warehouses` |
| Archivo Go | `snake_case.go` | `register_entry.go` |
| Tipo exportado | `PascalCase` | `MovementDocument` |
| Función/método | `PascalCase` si exportado; `camelCase` si no | `RegisterEntry`, `calculateDelta` |
| Interfaz | nombre de acción o `-er` | `MovementRegistrar`, `Clock` |
| Constante | `camelCase` o `PascalCase` según exportación | `boardFootToCubicMeter` |
| Tabla SQL | plural, `snake_case` | `movement_documents` |
| Columna SQL | singular, `snake_case` | `warehouse_id` |
| PK | `id` | `id` |
| FK | `<entidad>_id` | `variant_id` |
| Booleano | `is_`, `allow_`, `requires_` | `is_below_zero` |
| Índice | `idx_<tabla>_<columnas>` | `idx_stock_balances_warehouse_id` |
| Único | `uq_<tabla>_<columnas>` | `uq_idempotency_keys_scope` |
| Check | `ck_<tabla>_<regla>` | `ck_movement_lines_quantity_positive` |
| Migración | `NNNN_descripcion.sql` | `00005_inventory.sql` |

### 7.2 DTOs

**Backend:**

- Requests en `handlers/dto/*_request.go`; commands en `usecases/commands.go`. No se mezclan.
- Validación de formato con `go-playground/validator`; reglas de negocio en el caso de uso.
- Decimales como `string` en JSON; se convierten a `pgtype.Numeric`/`big.Rat` en el borde.
- Fechas ISO-8601 UTC; IDs UUID como string.
- Respuestas explícitas: no se serializan structs de `sqlc` ni entidades de dominio.
- Campos de costo: se omiten para roles sin permiso; el mapper de respuesta decide en el borde, no el handler por su cuenta.
- `CreateEntryRequest { warehouse_id string, movement_date string, supplier *string, lines []EntryLineRequest }`.
- `EntryLineRequest.unit_cost` es `*string`: la obligatoriedad para Dueño y Administrativo se encuentra como **PENDIENTE DE DECISIÓN DEL DUEÑO** (en la Entrega 4B es opcional; si se omite, queda pendiente de costeo). Para el Encargado debe omitirse (`nil`); si el Encargado lo envía, el caso de uso rechaza la solicitud en su totalidad con `422 unit_cost_not_allowed` (no se ignora en silencio ni se crea el ingreso sin costo).
- `MovementLineResponse` incluye `unit_cost *string` con `omitempty` (solo serializado para Dueño y Administrativo; omitido para Ventas y Encargado) y `cost_pending bool` (derivado de `type = 'ingreso' AND unit_cost IS NULL`).
- `PendingCostLineResponse { line_id, document_id, movement_date, warehouse_id, warehouse_name, supplier, variant_id, canonical_key, product_name, quantity, cost_pending }` para la bandeja de pendientes.
- `CompleteCostRequest { unit_cost string }` y `CompleteCostResponse { line_id, unit_cost, cost_pending, completed_at, completed_by }`.
- `CostAdjustmentRequest { new_unit_cost, reason, observation }` y `CostAdjustmentResponse { adjustment_id, line_id, old_unit_cost, new_unit_cost, created_at, created_by }`.
- Sin `omitempty` en campos obligatorios; sí en opcionales y en costos omitidos por falta de permiso.

**Frontend:**

- Interfaces `readonly` en `data-access/*.models.ts`.
- Nombres espejo del backend: `CreateEntryRequest`, `EntryResponse`, `PendingCostItem`, `CompleteCostRequest`, `CostAdjustmentRequest`.
- El modelo de formulario y petición del Encargado no contiene ni envía `unitCost`.
- Decimales y fechas como `string`; no se convierten a `number` para almacenar.
- Los modelos de vista (`EntryLineVm`, `PendingCostVm`) se derivan en el store; no se envían a la API.
- Los errores usan `DomainError` con `code`, `message`, `details`, `request_id`.

### 7.3 Pruebas

| Nivel | Backend | Frontend |
| --- | --- | --- |
| Unidad | `domain/*_test.go`, `usecases/*_test.go` | stores y pipes con `TestBed` o instancia directa |
| Integración | `tests/integration` con `testcontainers-go` | componentes con `TestBed` + `HttpTestingController` |
| Contrato | handlers con `httptest` | servicios con `HttpTestingController` |
| Arquitectura | `tests/arch/imports_test.go` | `scripts/check-import-boundaries.mjs` |
| Concurrencia | `-race` y repetición de escenarios | no aplica |

Nombres:

- Go: `TestRegisterEntry_RejectsInsufficientStock`, `t.Run("flag_off", ...)`.
- TypeScript: `describe('EntryStore')`, `it('no permite enviar sin líneas')`.

### 7.4 Fechas, decimales y moneda

- Backend guarda `timestamptz` en UTC; la fecha de negocio se calcula en `America/Lima`.
- Frontend muestra en `America/Lima`; las fechas `date` se muestran sin conversión de zona.
- Montos y medidas: `numeric` en base, `string` en JSON, `Intl.NumberFormat('es-PE')` para mostrar.
- Redondeo a 2 decimales solo al mostrar o cotizar; nunca al persistir.
- El stock es entero; el volumen, área y merma son derivados.

---

## 8. Makefile, CI y comandos

Comandos previstos en la raíz:

```text
make up            # levanta Compose de desarrollo
make down          # baja Compose
make migrate       # aplica migraciones goose
make sqlc          # regenera código sqlc por módulo
make test          # pruebas backend + frontend
make arch          # test de arquitectura backend
make lint          # vet + lint de fronteras frontend
make build         # build de API y SPA
```

CI mínimo (`.github/workflows/ci.yml`). Los comandos Go se ejecutan desde `backend/` y los de Node desde `frontend/`:

1. `go vet ./...`
2. `go test ./...`
3. `go test ./tests/arch`
4. `npm ci`
5. `npm run lint:boundaries`
6. `npm test -- --watch=false`
7. `npm run build`

Las pruebas de integración con `testcontainers-go` pueden ejecutarse en un job separado si el runner no tiene Docker; en local son obligatorias antes de aprobar una fase.

---

## 9. Criterios de aceptación de este documento

- El árbol del backend incluye `cmd`, `internal/<módulo>/{handlers,usecases,repositories,domain}`, `platform`, `db/migrations`, `db/queries` y `tests`.
- El árbol del frontend incluye `core`, `shared`, `layout`, `features` con lazy loading, guards, interceptores y stores con Signals.
- La regla de dependencias del `01` está expresada como matriz y se hace cumplir con un test de arquitectura y un chequeo de imports del frontend.
- El Unit of Work, la constante `423.776` y el catálogo de errores tienen ubicación única y explícita.
- Las convenciones de nombres, DTOs y pruebas están definidas para backend y frontend.
- Las pantallas de ingreso, salida, recepción y costos pendientes tienen estructura mobile-first, estados, validaciones y manejo de errores.
- El Encargado no recibe ni envía `unit_cost`; el costo pendiente se deriva de `NULL` y se completa una sola vez con auditoría, con ajuste posterior append-only.
- No se introduce código de aplicación ni dependencias no aprobadas.

---

## 10. Decisiones y pendientes

1. **Costo en transferencias por referencia:** `transfer_lines.source_movement_line_id` y `movement_lines.source_entry_line_id` guardan una referencia directa a la línea del último ingreso de la variante en la sede origen. El costo de la transferencia y de la recepción se **resuelve dinámicamente por referencia** (incluyendo ajustes append-only). Si el ingreso de origen tenía costo pendiente (`unit_cost IS NULL`), completarlo en la sede origen lo resuelve automáticamente en toda la cadena (origen, tránsito y destino), sin generar `NULL`s estáticos huérfanos ni tareas de completado en la sede destino. Si en la sede origen no existe ningún ingreso previo con costo para esa variante, queda sin costo de referencia (`NULL` sin generar pendiente; se computa como sin costo en reportes).
2. **Apertura y costo opcional:** se bloquea el batch si una variante ya tiene apertura en esa sede. `unit_cost` es opcional en la plantilla: si queda `NULL`, no va a ingresos pendientes sino a la vista *"Apertura sin costo"*, completable una sola vez desde `NULL` por Dueño y Administrativo en sedes asignadas.
3. **Merma de corte:** se registra el motivo y la observación en `movement_documents`; la cantidad se deriva de las líneas y no se persiste.
4. **PostgreSQL:** mínimo 15 por `NULLS NOT DISTINCT`; Compose y testcontainers fijan `postgres:16`.
5. **Runner de pruebas frontend:** se usa el que configure Angular CLI; no se agrega un framework E2E en el MVP.
6. **UI:** componentes propios en `shared/ui`; no se agrega una librería de componentes ni CSS framework sin aprobación.
7. **Alertas y outbox:** `notifications` es dueño de `alerts` y `outbox`. `inventory` lo invoca como puerto transaccional con el mismo `Tx`; `notifications` no importa `inventory` ni ningún otro módulo de negocio. Esto evita un ciclo y mantiene la atomicidad del flujo de stock.
8. **Costo en ingreso para Encargado y pendientes (decisión aplicada: opción C con control; obligatoriedad Dueño/Admin PENDIENTE DE DECISIÓN DEL DUEÑO):** el Encargado registra ingresos sin `unit_cost`; la línea queda con `cost_pending = true`, derivado estrictamente de `document_type = 'ingreso'` sin registro en `movement_line_costs` y no revertida. Para Dueño y Administrativo la obligatoriedad del costo queda como **PENDIENTE DE DECISIÓN DEL DUEÑO** (en 4B es opcional). Si el Encargado envía `unit_cost`, la solicitud se rechaza en su totalidad con `422 unit_cost_not_allowed`. Ajustes, cortes, aperturas y recepciones de transferencia nunca generan pendientes de ingreso. Dueño y Administrativo completan el costo una sola vez en `movement_line_costs`, auditado y respetando el alcance por sede (`user_warehouses`). Correcciones posteriores se registran como `movement_line_cost_adjustments` (append-only) y nunca editan `movement_lines`. La confidencialidad está garantizada en stock, kardex y transferencias, avalada por `cost_visibility_test.go`.
9. **Permiso de salida sin stock (`salida_sin_stock`):** asignado a Dueño, Administrativo y Ventas; NO a Encargado de almacén. Todo intento de salida que deje saldo `< 0` ejecutado por un Encargado es rechazado con `403 negative_stock_forbidden`.
