# 01 — Análisis y arquitectura

**Proyecto:** sistema de inventario maderero (maderera familiar, Perú)
**Fase:** 0 — Diseño técnico
**Estado:** propuesta para aprobación
**Fuente de verdad:** `PLAN_FASES.md`

---

## 1. Propósito del documento

Este documento fija la arquitectura general del sistema antes de escribir código: contexto, alcance, stack, módulos, fronteras, reglas de dependencia, convenciones de API y criterios transversales. Los detalles de modelo de datos, inventario, seguridad, despliegue y pruebas se desarrollan en los documentos 02 a 08.

No contiene código de aplicación. Las decisiones aquí descritas son vinculantes para las fases siguientes salvo aprobación explícita en contrario.

---

## 2. Contexto del negocio

- Maderera familiar con tres sedes: **Paita** (principal), **Chiclayo** y **Talara**.
- Hoy no existe inventario formal; el control es manual o inexistente.
- Productos iniciales: **tablones** y **triplay**.
- Usuarios: entre 1 y 5, con uso principal desde el celular (**mobile-first**).
- Moneda referencial: **PEN**. Idioma: español (Perú). Zona horaria: `America/Lima`, almacenamiento en UTC con `timestamptz`.
- Fuera de alcance del MVP: facturación electrónica, contabilidad, fotos, operación offline.

### 2.1 Problema a resolver

1. Saber con confianza **cuánto hay** de cada variante en cada sede.
2. Registrar **entradas y salidas** con trazabilidad de usuario, fecha y motivo.
3. Mover mercadería entre sedes sin perder el hilo de lo despachado y lo recibido.
4. Detectar faltantes y stock mínimo a tiempo, desde el celular.
5. Permitir una carga inicial ordenada, sede por sede.

### 2.2 Éxito del MVP

Un usuario de una sede puede, en pocos toques desde el celular: consultar stock, registrar un ingreso o una salida, recibir una transferencia y ver el kardex. El dueño puede ver consolidado, ajustes y alertas. La conciliación `saldo = suma de movimientos` se cumple siempre.

---

## 3. Alcance

### 3.1 Dentro del MVP

| Capacidad | Fase |
| --- | --- |
| Login, roles y alcance por sede | 2 |
| Catálogo extensible de productos y variantes | 3 |
| Ingresos, salidas, ajustes, kardex y stock | 4 |
| Transferencias entre sedes y operación de corte | 5 |
| Carga inicial por Excel/CSV y alertas en la app | 6 |
| Despliegue en VPS con HTTPS y backups | 7 |

### 3.2 Fuera del MVP

- Facturación electrónica y contabilidad.
- Fotos de productos.
- Operación offline / sincronización.
- Costo promedio y valorización contable.
- Aprobación de ajustes.
- WhatsApp (fase 8, opcional).
- Multiempresa. El sistema es de una sola empresa con múltiples sedes.

---

## 4. Principios de diseño

1. **Integridad primero.** Ninguna optimización justifica un saldo incorrecto. Todo cambio de stock es transaccional y auditables.
2. **Simplicidad.** Monolito modular, una sola base de datos, una sola instancia de API. Sin microservicios, sin colas externas, sin cache distribuida.
3. **El dominio calcula, la base guarda hechos.** Pie tablar y m³ se derivan en dominio; nunca se persisten. La base guarda piezas, medidas nominales, precios y movimientos.
4. **Ledger inmutable.** Los movimientos no se editan ni se borran en cantidad, sede, variante ni motivo; se corrigen con movimientos inversos. `unit_cost` es el único campo completable, una sola vez y desde `NULL`; las correcciones posteriores son ajustes de costo append-only y auditados.
5. **Un solo dueño del stock.** Solo el módulo `inventory` escribe `stock_balances` y `movement_*`.
6. **Permisos en el backend.** Los guards de Angular son experiencia de usuario; la autorización real vive en el caso de uso.
7. **Mobile-first.** Las pantallas críticas se diseñan primero para una mano y pantalla pequeña.
8. **Extensible por datos.** Agregar un tipo de producto o una sede no requiere migraciones ni cambios de frontend.

---

## 5. Stack tecnológico

Stack cerrado y obligatorio. No se agregan tecnologías sin justificación escrita y aprobación.

| Capa | Tecnología | Uso |
| --- | --- | --- |
| Frontend | Angular moderno (standalone components) | SPA mobile-first |
| Frontend | Signals + RxJS | Estado local y flujos asíncronos |
| Frontend | Formularios reactivos | Validación y formularios dinámicos |
| Frontend | Lazy loading por feature | Carga por módulo funcional |
| Backend | Go + `chi` | API REST, monolito modular |
| Backend | `pgx` + `sqlc` | Acceso a PostgreSQL tipado |
| Backend | `goose` | Migraciones versionadas |
| Backend | `golang-jwt/v5` | Access tokens |
| Backend | `argon2id` | Hash de contraseñas y refresh tokens |
| Backend | `go-playground/validator` | Validación de entrada |
| Backend | `excelize` | Importación/exportación Excel |
| Backend | `log/slog` | Logs estructurados |
| Backend | `testing` + `testcontainers-go` | Pruebas con PostgreSQL real |
| Base de datos | PostgreSQL | FK, CHECK, índices, transacciones, JSONB |
| Despliegue | Docker Compose + Caddy | HTTPS, proxy, serving del frontend |
| Backups | `pg_dump` | Respaldo diario |

### 5.1 Decisiones de infraestructura

- **Una sola instancia de API** y **una sola base de datos**. El volumen esperado no exige escalado horizontal.
- **Caddy** termina TLS, sirve los archivos estáticos de Angular y hace proxy de `/api` al backend.
- **Migraciones automáticas al arrancar la API** con `goose`, controladas y versionadas en el repositorio.
- **Secretos solo por variables de entorno**, nunca en el repositorio.

---

## 6. Arquitectura general: monolito modular

### 6.1 Diagrama de módulos

```mermaid
flowchart TD
    subgraph Cliente
        A[Angular SPA mobile-first]
    end

    subgraph API[Monolito modular Go]
        H[Handlers HTTP]
        M1[identity]
        M2[warehouses]
        M3[catalog]
        M4[inventory]
        M5[transfers]
        M6[imports]
        M7[notifications]
        M8[audit]
        P[platform: config, db, http, errors, auth, logging]
    end

    DB[(PostgreSQL)]
    OB[(outbox)]
    EXT[Adaptadores externos<br/>WhatsApp fase 8]

    A -->|REST /api| H
    H --> M1 & M2 & M3 & M4 & M5 & M6 & M7
    M1 & M2 & M3 & M4 & M5 & M6 & M7 --> P
    P --> DB
    M4 --> DB
    M7 --> OB
    OB -.-> EXT
```

### 6.2 Por qué monolito modular

- **Volumen y equipo:** 1 a 5 usuarios y un equipo pequeño no justifican la complejidad operativa de microservicios.
- **Transacciones:** el flujo crítico (despachar una transferencia) debe descontar stock, insertar movimiento y actualizar la transferencia en **una sola transacción**. Un monolito con una base de datos lo resuelve de forma natural; microservicios exigirían sagas y compensaciones.
- **Simplicidad de despliegue:** un Compose con `caddy`, `api`, `db` y `backup` es operable por el dueño o un técnico.
- **Modularidad interna:** las fronteras se respetan por paquetes, interfaces y reglas de dependencia, no por red. Esto permite extraer un módulo más adelante si hiciera falta.

### 6.3 Reglas de dependencia

1. `platform` no depende de ningún módulo de negocio.
2. Los módulos de negocio dependen de `platform`, nunca al revés.
3. `identity` no depende de módulos de negocio.
4. Las dependencias apuntan en una sola dirección; no se permiten ciclos.
5. La comunicación entre módulos es **síncrona en proceso** y puede compartir la misma transacción de base de datos.
6. `inventory` es el único módulo que escribe stock. Los demás le solicitan movimientos.
7. `audit` se consume como puerto/interface; los módulos no escriben directo en `audit_log` salvo a través de ese puerto.

### 6.4 Orden de dependencias propuesto

```text
platform
  └── identity
        └── warehouses
              └── catalog
                    └── inventory
                          └── transfers
                                └── imports

notifications → identity, warehouses (destinatarios); inventory lo invoca como puerto transaccional de alertas/outbox
audit         → platform (puerto); lo invocan los demás módulos
```

`imports` depende de `catalog` e `inventory`; no al revés.

La relación entre `warehouses` y `catalog` existe porque los precios de venta son por variante y sede: `catalog` referencia `warehouses` en `variant_prices`, y `warehouses` no conoce el catálogo.

---

## 7. Capas dentro de cada módulo

Cada módulo de negocio se organiza en tres capas, con dependencias hacia adentro:

```text
handlers (HTTP)  →  casos de uso  →  repositorios (sqlc/pgx)  →  PostgreSQL
```

| Capa | Responsabilidad | Reglas |
| --- | --- | --- |
| **Handlers** | Parsear request, validar formato, autenticar, mapear errores a HTTP. | Sin reglas de negocio. No acceden a la base directamente. |
| **Casos de uso** | Reglas de negocio, permisos, transacciones, invariantes, idempotencia. | Única capa que abre transacciones. Devuelve errores de dominio tipados. |
| **Repositorios** | Consultas y escrituras tipadas con `sqlc`/`pgx`. | Sin reglas de negocio. Reciben y usan la transacción activa. |

### 7.1 Transacciones y unidad de trabajo

- El **caso de uso** abre la transacción y la pasa a los repositorios.
- Cuando un módulo necesita otro (p. ej. `transfers` → `inventory`), comparte la misma transacción mediante un **Unit of Work** provisto por `platform`.
- Si cualquier paso falla, se revierte todo. No hay estados intermedios visibles.
- El bloqueo de filas de saldo se hace **siempre en el mismo orden**: primero variante, luego sede.

### 7.2 Errores

- Errores de dominio tipados: `not_found`, `conflict`, `validation`, `forbidden`, `unprocessable`, `idempotent_replay`.
- El handler traduce el error a un **formato uniforme** y código HTTP.
- Los errores internos se registran con `slog` y se devuelven sin filtrar detalles sensibles.

Formato uniforme de error:

```json
{
  "error": {
    "code": "validation_error",
    "message": "La cantidad debe ser mayor que cero.",
    "details": [
      { "field": "lines[0].quantity", "issue": "must_be_positive" }
    ],
    "request_id": "req_01J..."
  }
}
```

---

## 8. Módulos y responsabilidades

### 8.1 `identity`

- Usuarios, roles, sesiones y tokens.
- Login, refresh rotativo, logout.
- Contraseñas con `argon2id`.
- Middleware de autenticación y autorización.
- Provee el **usuario autenticado** y sus permisos al resto de módulos.

No conoce stock, catálogo ni sedes.

### 8.2 `warehouses`

- CRUD de sedes (solo dueño).
- Asignación de usuarios a sedes (`user_warehouses`).
- Configuración por sede, incluido el flag de **stock negativo**.
- Provee validación de alcance por sede.

### 8.3 `catalog`

- Tipos de producto y definiciones de atributos.
- Productos y variantes (atributos en JSONB + clave canónica única).
- Precios de venta por variante y sede con historial.
- Perfiles de medida por tipo de producto (tablón, triplay).
- Validación de atributos contra la definición del tipo.

No escribe stock.

### 8.4 `inventory`

- **Único escritor de stock.**
- Documentos y líneas de movimiento (ingreso, salida, ajuste, apertura, inverso, corte).
- `stock_balances`, `movement_reasons`, `min_stock`.
- Stock negativo controlado, lista "por regularizar".
- Kardex y consultas de stock por sede y consolidado.
- Idempotencia de operaciones críticas.

### 8.5 `transfers`

- Orquesta transferencias entre sedes.
- Estados `despachada`, `recibida`, `anulada`.
- Al despachar, solicita a `inventory` el movimiento de salida en origen.
- Al recibir, solicita el movimiento de ingreso en destino y registra diferencias por línea.
- Al anular (solo desde `despachada`), solicita el movimiento inverso en origen.
- No escribe stock por sí mismo.

### 8.6 `imports`

- Plantilla Excel/CSV de estructura fija.
- Importación en dos pasos: validar/vista previa y confirmar.
- Genera un movimiento `apertura` por sede a través de `inventory`.
- Registra `import_batches` con resultado por fila.

### 8.7 `notifications`

- Dueño de `alerts` y `outbox`; recibe comandos de `inventory` en la misma transacción.
- Alertas de stock mínimo, stock negativo, diferencia de transferencia y conciliación.
- Bandeja de alertas y avisos al dueño; la lista "por regularizar" se consulta en `inventory`.
- Procesa `outbox` para canales externos; en el MVP entrega **in-app** y WhatsApp se agrega como adaptador en fase 8.
- No conoce `inventory`: recibe los datos ya calculados por un puerto transaccional.

### 8.8 `audit`

- Registro append-only de operaciones sensibles.
- Guarda usuario, IP, acción, entidad, antes y después en JSONB, timestamp.
- Se escribe dentro de la **misma transacción** del caso de uso que origina la operación sensible; si la transacción falla, la auditoría no se persiste.
- Se consume mediante un puerto; no contiene reglas de negocio.

### 8.9 `platform`

Infraestructura compartida, sin lógica de negocio:

- Configuración por variables de entorno.
- Conexión y pool de PostgreSQL, Unit of Work.
- Servidor HTTP, middleware común, manejo de errores.
- Autenticación base y contexto de request.
- Logging estructurado con `slog`.
- Utilidades de tiempo (`America/Lima` ↔ UTC) y paginación.

---

## 9. Fronteras y contrato entre módulos

### 9.1 Regla del stock

- `inventory` expone casos de uso tipo: `RegistrarIngreso`, `RegistrarSalida`, `RegistrarAjuste`, `RegistrarApertura`, `RegistrarInverso`, `RegistrarCorte`, `CompletarCostoIngreso`, `AjustarCostoLinea`.
- `transfers` e `imports` **no** tocan `stock_balances` ni `movement_*` directamente; llaman a esos casos de uso.
- Cada caso de uso de `inventory` recibe la transacción activa y valida permisos y sede.

### 9.2 Eventos internos y outbox

- Para efectos secundarios que no deben bloquear la operación (alertas, avisos, WhatsApp futuro) se usa **outbox transaccional**.
- La operación de negocio inserta el evento en `outbox` dentro de la misma transacción.
- `audit_log` y `outbox` se escriben en la **misma transacción** que el cambio de negocio: no hay escritura diferida ni best-effort para la auditoría.
- Un worker de `notifications` lee, procesa y marca eventos; los fallos se reintentan con backoff.
- La pérdida o falla de una notificación **nunca** revierte ni bloquea el movimiento de stock.

### 9.3 Catálogo y variantes

- `catalog` es la fuente de verdad de variantes y precios.
- `inventory` referencia variantes por ID y no modifica atributos.
- La clave canónica de variante es única y estable; es la base para evitar duplicados.

---

## 10. API REST: convenciones

- Base: `/api`. Recursos en plural y sustantivos: `/api/products`, `/api/variants`, `/api/movements`, `/api/transfers`.
- Verbos HTTP estándar. Las operaciones de negocio con efecto propio usan subrutas de acción: `POST /api/transfers/{id}/dispatch`, `POST /api/transfers/{id}/receive`, `POST /api/transfers/{id}/cancel`.
- Fechas en ISO-8601 UTC (`timestamptz`); el frontend muestra en `America/Lima`.
- Montos y medidas: `numeric` en base; JSON los transporta como string decimal para evitar pérdida de precisión. El redondeo a 2 decimales ocurre solo al mostrar o cotizar.
- Paginación por cursor o `limit`/`offset` simple; el MVP prioriza simplicidad.
- **Idempotencia:** las operaciones críticas aceptan `Idempotency-Key`. Repetir la misma petición devuelve el resultado original sin duplicar el movimiento.
- **Autorización:** el handler autentica; el caso de uso autoriza por rol y sede. Un usuario solo opera sobre sedes asignadas, salvo el dueño.
- **Campos sensibles:** los roles sin permiso de costos (Ventas y Encargado) no reciben costos históricos en las respuestas. En ingreso, el Encargado no recibe ni envía `unit_cost`; la línea queda con `cost_pending = true` y Dueño/Administrativo la completan una sola vez. El filtrado ocurre en la capa de caso de uso/serialización.

### 10.1 Códigos de estado

| Situación | Código |
| --- | --- |
| Creación exitosa | `201` |
| Lectura/actualización exitosa | `200` |
| Validación de entrada | `400` |
| No autenticado | `401` |
| Sin permiso o sede fuera de alcance | `403` |
| No encontrado | `404` |
| Conflicto de estado o idempotencia incompatible | `409` |
| Regla de negocio violada | `422` |
| Error interno | `500` |

---

## 11. Seguridad (resumen)

Detalle completo en `06-seguridad.md`.

- **Access token JWT corto** (aprox. 15 min) con `golang-jwt/v5`.
- **Refresh token rotativo** almacenado como hash; se invalida al usarse y ante reuso.
- **Contraseñas y refresh tokens** con `argon2id`.
- **Permisos como mapa rol → permisos en código**, validados en el caso de uso.
- **Alcance por sede** verificado en cada operación, no solo en el middleware.
- **Auditoría** de operaciones sensibles con antes/después.
- Límite de intentos de login y cabeceras de seguridad en fase 7.

---

## 12. Consistencia e integridad de datos

Se hacen cumplir las invariantes de `PLAN_FASES.md`:

1. Todo cambio de stock ocurre en la misma transacción que inserta el movimiento y actualiza `stock_balances`.
2. Solo `inventory` escribe stock.
3. Bloqueo de filas de saldo siempre en el mismo orden: variante, luego sede.
4. Los movimientos no se editan ni se borran en cantidad, sede, variante ni motivo. `unit_cost` solo se completa una vez desde `NULL`; las correcciones son ajustes de costo append-only y auditados.
5. Si el stock negativo está desactivado en la sede, ninguna operación deja el saldo bajo cero.
6. Una sede nueva se agrega con un registro, sin cambios de código.
7. Los atributos de variante se validan contra la definición del tipo; la clave canónica es única.
8. Las operaciones críticas aceptan clave de idempotencia.
9. Un job de verificación compara cada saldo con la suma de sus movimientos.

### 12.1 Valores derivados

- **No se persisten** pie tablar ni m³.
- Se calculan en el dominio a partir de medidas nominales y cantidad de piezas.
- `pie tablar = espesor(") × ancho(") × largo(pies) ÷ 12`.
- `m³ = pie tablar ÷ 423.776`, con la constante definida en un solo lugar del dominio.
- El stock se guarda en **piezas enteras**; el volumen siempre se deriva.
- El redondeo a 2 decimales es solo de presentación/cotización.

### 12.2 Verificación periódica

- Un job compara `stock_balances` contra la suma de `movement_lines` por variante y sede.
- Una diferencia genera alerta al dueño y queda registrada para investigación.
- La verificación **no corrige** automáticamente: la corrección es un ajuste explícito y auditado.

### 12.3 Fecha del movimiento

- La **fecha del movimiento** es la fecha de negocio en `America/Lima`, no la fecha del servidor ni la del momento de recepción del request.
- Se calcula en el dominio tomando el inicio del día en `America/Lima` y se persiste en **UTC** (`timestamptz`).
- `created_at` conserva el instante real del servidor en UTC para auditoría; el kardex ordena por `movement_date` y, como desempate, por `created_at`.

---

## 13. Auditoría y trazabilidad

- Todo movimiento registra **usuario**, fecha/hora UTC y motivo cuando corresponde.
- Las operaciones sensibles (usuarios, sedes, catálogo, ajustes, anulaciones) escriben en `audit_log` con estado antes y después.
- `audit_log` es append-only.
- La trazabilidad de una variante se puede reconstruir desde su kardex (movimientos) y sus correcciones.

---

## 14. Notificaciones y alertas

- **Stock mínimo** por variante y sede: se evalúa al cambiar stock y se materializa en `alerts`.
- **Stock negativo / por regularizar:** cada salida "sin stock" entra a una lista; se cierra automáticamente cuando cualquier movimiento deja el saldo en `>= 0`.
- **Diferencias de transferencia:** faltantes o dañados quedan visibles para el dueño.
- **Ajustes:** listado visible para el dueño.
- Entrega in-app en el MVP. `outbox` queda listo para WhatsApp (fase 8) con reintentos y backoff.

---

## 15. Frontend (resumen)

Detalle de estructura en `04-estructura-carpetas.md`.

- Angular con **standalone components** y **lazy loading por feature**.
- **Signals** para estado de UI y sesión; **RxJS** para HTTP y flujos asíncronos.
- **Formularios reactivos**, incluidos formularios dinámicos generados desde `attribute_definitions`.
- **Guards** solo para experiencia de usuario; la seguridad real está en el backend.
- Interceptor HTTP con manejo uniforme de errores y renovación de token.
- Selector de **sede activa**; las pantallas respetan el alcance del usuario.
- Diseño **mobile-first**: acciones críticas en pocos toques, botones grandes, listas con búsqueda rápida.

---

## 16. Despliegue (resumen)

Detalle completo en `07-despliegue.md`.

```text
VPS
└── Docker Compose
    ├── caddy   → HTTPS, estáticos Angular, proxy /api
    ├── api     → Go, migraciones goose al arrancar
    ├── db      → PostgreSQL con volumen persistente
    └── backup  → pg_dump diario a destino externo (por definir)
```

- Secretos por variables de entorno.
- Migraciones automáticas y controladas.
- Backups diarios con prueba de restauración documentada.
- Logs estructurados y rotación a cargo de Docker.

---

## 17. Supuestos explícitos

1. **Volumen:** menos de 5 000 variantes por sede y menos de 500 movimientos por día. Los índices se dimensionan para ese rango; no se agregan índices especulativos.
2. **Concurrencia:** 1 a 5 usuarios simultáneos. Una sola instancia de API.
3. **Datos:** una sola empresa; múltiples sedes. No hay multi-tenant.
4. **Importaciones:** archivos pequeños (miles de filas), procesados en dos pasos.
5. **Precisión:** medidas nominales; conversión a pulgadas/pies al guardar cuando corresponda.
6. **Precios:** soles por pie tablar; el m³ se deriva. Ventas y Encargado no ven costos históricos; el Encargado registra ingresos sin `unit_cost` y la línea queda pendiente hasta que Dueño/Administrativo la completa una sola vez.
7. **WhatsApp:** fuera del MVP; el trámite con Meta debe iniciarse desde ya.
8. **Backups:** destino externo y RPO quedan por definir antes de fase 7.
9. **VPS y dominio:** proveedor, dominio y correo por definir antes de fase 7.
10. **Textos de importación:** los entrega el dueño antes de fase 6.

---

## 18. Decisiones diferidas

| # | Decisión | Necesaria antes de | Tratamiento en el diseño |
| --- | --- | --- | --- |
| 6 | Destino de backups y RPO | Fase 7 | `07` deja el destino parametrizable |
| 7 | Proveedor VPS, dominio y correo | Fase 7 | `07` usa variables de entorno |
| 8 | Textos actuales de inventario | Fase 6 | `06`/import define plantilla fija adaptable |
| 10 | Siguiente tipo de producto | Opcional | El modelo por `attribute_definitions` lo soporta sin migración |

---

## 19. Riesgos y mitigaciones

| Riesgo | Impacto | Mitigación |
| --- | --- | --- |
| Saldos inconsistentes por concurrencia | Alto | Transacción única + `SELECT … FOR UPDATE` en orden fijo + pruebas de concurrencia |
| Deadlocks en transferencias cruzadas | Alto | Orden de bloqueo determinista + pruebas Paita ↔ Talara |
| Atributos de variante mal validados | Medio | Validación contra `attribute_definitions` + clave canónica única |
| Duplicados por doble toque en celular | Medio | `Idempotency-Key` en operaciones críticas |
| Datos sucios en carga inicial | Medio | Importación en dos pasos con errores por fila |
| UX compleja en celular | Medio | Pantallas mobile-first con pocos toques |
| Pérdida de datos | Alto | Backups diarios + prueba de restauración |
| Demora del trámite de WhatsApp | Bajo (MVP) | Canal in-app; iniciar trámite con Meta desde ya |

---

## 20. Índice de entregables de la Fase 0

| Documento | Contenido |
| --- | --- |
| `01-analisis-y-arquitectura.md` | Este documento |
| `02-modelo-dominio.md` | Modelo de dominio, tablas, claves, CHECK e índices |
| `02-erd.mmd` | ERD en Mermaid (`erDiagram`) |
| `03-estrategia-inventario.md` | Unidades, movimientos, bloqueos, idempotencia, stock negativo |
| `04-estructura-carpetas.md` | Árbol de frontend y backend |
| `05-flujos.md` | Ingreso, salida, transferencia y corte |
| `06-seguridad.md` | JWT, refresh, argon2id, permisos, auditoría |
| `07-despliegue.md` | Compose, variables, migraciones, backups |
| `08-plan-pruebas.md` | Estrategia y casos de prueba |

---

## 21. Criterio de aceptación de la Fase 0

- El ERD cubre todas las decisiones de la sección 1 de `PLAN_FASES.md`.
- No existen columnas de volumen persistidas; todo valor derivado se calcula en dominio.
- Cada regla de negocio tiene al menos una prueba identificada en `08`.
- El dueño aprueba este documento y el modelo de datos antes de la Fase 1.
