# Sistema de inventario maderero: plan por fases

Documento de trabajo para el agente (opencode). Léelo completo antes de empezar. Trabaja **una fase a la vez**, entrega los resultados indicados y detente para revisión antes de pasar a la siguiente.

## 0. Contexto resumido

Maderera familiar en Perú con tres sedes (Paita principal, Chiclayo, Talara). Hoy no tiene inventario. Productos iniciales: tablones y triplay. Usuarios: 1 a 5, uso principal desde celular (mobile-first). Moneda PEN referencial. Fuera de alcance: facturación electrónica y contabilidad. Idioma: solo español (Perú). Zona horaria: America/Lima (guardar en UTC con `timestamptz`).

**Stack obligatorio**

- Frontend: Angular moderno, standalone components, Signals + RxJS, formularios reactivos, lazy loading por feature.
- Backend: Go, API REST, monolito modular, capas handlers / casos de uso / repositorios.
- Base de datos: PostgreSQL (FK, CHECK, índices, transacciones, auditoría).
- Despliegue: Docker Compose en VPS con Caddy (HTTPS), migraciones automáticas y backups.
- Librerías acordadas: `chi`, `pgx` + `sqlc`, `goose`, `golang-jwt/v5`, `argon2id`, `go-playground/validator`, `excelize`, `log/slog`, `testing` + `testcontainers-go`. No añadir otras sin justificarlas por escrito.

## 1. Decisiones de negocio ya cerradas

| Tema                 | Decisión                                                                                                                                                                                               |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Medidas              | Nominales. Espesor y ancho en pulgadas, largo en pies. Si se digita otra unidad, se convierte al guardar.                                                                                              |
| Pie tablar por pieza | `espesor(") × ancho(") × largo(pies) ÷ 12`                                                                                                                                                             |
| m³                   | `pie tablar ÷ 423.776` (constante en un solo lugar del dominio)                                                                                                                                        |
| Precisión            | Valores exactos con `numeric`, nunca `float`. Redondeo a 2 decimales solo al mostrar o cotizar. El stock se guarda en piezas enteras; el volumen siempre se deriva.                                    |
| Precio               | Se guarda en soles por pie tablar, por variante y sede, con historial. El m³ se deriva. La unidad de venta se elige en cada operación.                                                                 |
| Costos               | Solo se registra el costo en cada ingreso y el precio de venta. Sin costo promedio. Los roles sin permiso de costos (Ventas y Encargado) no ven costos históricos en consultas (la API no los devuelve). En ingreso, Dueño y Administrativo registran el costo obligatorio; el Encargado no lo ve ni lo digita y la línea queda con costo pendiente (derivable de `unit_cost IS NULL`) para que Dueño o Administrativo lo completen una sola vez. |
| Lote                 | No es unidad de stock. El stock es por variante y sede. El ingreso guarda fecha, proveedor (texto) y costo.                                                                                            |
| Retazos              | Se manejan: un retazo es una variante con otro largo. Operación **Corte** (1 sale, N entran, atómica).                                                                                                 |
| Movimientos          | Documento con cabecera y varias líneas. Inmutables en cantidades, sede, variante y motivo; se corrigen solo con movimiento inverso. `unit_cost` es el único campo completable, una sola vez y desde `NULL`; luego solo se corrige con ajuste de costo auditado. Siempre registran usuario. |
| Motivos de salida    | Venta, merma, consumo interno, muestra, daño, devolución a proveedor, más campo de observaciones. Lista configurable.                                                                                  |
| Venta en MVP         | La salida por venta solo guarda una referencia de texto libre (cliente o N° de guía).                                                                                                                  |
| Transferencias        | Estados canónicos: `despachada → recibida`, y `anulada`. `despachada` = el origen ya descontó y la mercadería está en tránsito. `recibida` = el destino confirmó y sumó lo recibido; si lo recibido es menor, la diferencia se registra por línea (cantidad despachada, cantidad recibida, motivo faltante/dañado) sin crear un estado aparte. `anulada` = solo posible mientras esté `despachada`; revierte el descuento del origen con un movimiento inverso y la pueden ejecutar dueño, administrativo o encargado de la sede origen. Una transferencia `recibida` no se anula: cualquier error posterior se corrige con ajuste. Recibe el personal de la sede destino (incluye Ventas). |
| Ajustes              | Sin aprobación en el MVP. Motivo obligatorio, usuario y listado de ajustes para el dueño.                                                                                                              |
| Stock negativo       | **Permitido con control** (Opción A): la salida queda marcada "sin stock", exige observación, notifica al dueño y entra a una lista "por regularizar". Configurable por sede; desactivado por defecto. |
| Carga inicial        | Por sede, en fechas distintas, como movimiento `apertura`. Importación desde Excel/CSV con vista previa y validación antes de confirmar.                                                               |
| Alertas              | Stock mínimo por variante y sede. En la app desde el MVP; WhatsApp como adaptador en la última fase.                                                                                                   |
| Roles                | Dueño, administrativo, ventas, encargado de almacén. Un usuario puede tener varias sedes.                                                                                                              |
| Fotos y offline      | Fuera del MVP.                                                                                                                                                                                         |

### Matriz de permisos inicial

| Acción                      | Dueño           | Administrativo  | Ventas  | Encargado   |
| --------------------------- | --------------- | --------------- | ------- | ----------- |
| Ver stock                   | Todas las sedes | Sedes asignadas | Su sede | Su sede     |
| Registrar salidas           | Sí              | Sí              | Su sede | Su sede     |
| Salida sin stock (saldo < 0)| Sí              | Sí              | Su sede | No          |
| Registrar ingresos          | Sí              | Sí              | No      | Su sede     |
| Crear transferencias        | Sí              | Sí              | No      | Como origen |
| Recibir transferencias      | Sí              | Sí              | Su sede | Su sede     |
| Ajustes y cortes            | Sí              | Sí              | No      | Su sede     |
| Ver costos de compra        | Sí              | Sí              | No      | No          |
| Completar costos pendientes | Sí              | Sí              | No      | No          |
| Ajustar costos completados  | Sí              | Sí              | No      | No          |
| Crear productos y variantes | Sí              | Sí              | No      | No          |
| Usuarios y sedes            | Sí              | No              | No      | No          |

Los permisos se validan **siempre en el backend** (en el caso de uso, no solo en el middleware). Los guards de Angular son solo experiencia de usuario.

## 2. Invariantes que nunca se rompen

1. Todo cambio de stock ocurre en la misma transacción que inserta el movimiento y actualiza `stock_balances`.
2. Solo el módulo `inventory` escribe stock. Otros módulos le piden movimientos.
3. Las filas de saldo se bloquean (`SELECT … FOR UPDATE`) siempre en el mismo orden (variante, luego sede) para evitar deadlocks.
4. Los movimientos nunca se editan ni se borran en cantidad, sede, variante ni motivo. `unit_cost` es el único campo completable, una sola vez y desde `NULL`; las correcciones posteriores son ajustes de costo append-only y auditados.
5. Si el stock negativo está desactivado para la sede, ninguna operación puede dejar el saldo por debajo de cero.
6. Una sede nueva se agrega creando un registro, sin cambios de código.
7. Los atributos de variante se validan contra la definición del tipo de producto. La clave canónica es única.
8. Las operaciones críticas aceptan clave de idempotencia (doble toque en el celular).
9. Un job de verificación compara cada saldo con la suma de sus movimientos.

---

## Fase 0: Diseño técnico (sin código)

**Objetivo:** producir el diseño completo que guiará la implementación.

**Entregables** (en `/docs`):

- `01-analisis-y-arquitectura.md`: resumen de la arquitectura (monolito modular, módulos: identity, catalog, warehouses, inventory, transfers, imports, notifications, audit).
- `02-modelo-dominio.md` y `02-erd.mmd` (Mermaid `erDiagram`): tablas, claves, CHECK, índices. Debe incluir al menos `warehouses`, `users`, `user_warehouses`, `roles`, `product_types`, `attribute_definitions`, `products`, `variants` (JSONB + clave canónica), `variant_prices` (historial por sede), `stock_balances`, `movement_documents`, `movement_lines`, `movement_reasons`, `transfers` y líneas con estados, `min_stock`, `alerts`, `outbox`, `audit_log`, `import_batches`.
- `03-estrategia-inventario.md`: unidades y conversiones, perfil de medida por tipo de producto, flujo del movimiento, bloqueos, idempotencia, stock negativo controlado, corrección por movimiento inverso.
- `04-estructura-carpetas.md`: árbol de frontend y backend.
- `05-flujos.md`: flujo detallado de ingreso de tablones y salida de triplay, más transferencia con recepción y corte.
- `06-seguridad.md`: JWT de acceso corto + refresh rotativo con hash, argon2id, matriz de permisos como código, auditoría.
- `07-despliegue.md`: Compose con `caddy`, `api`, `db`, `backup`; variables de entorno; migraciones; backups.
- `08-plan-pruebas.md`.

**Criterio de aceptación:** el ERD cubre todas las decisiones de la sección 1 y ningún campo de medida se duplica (no hay columnas de volumen guardadas). El dueño del proyecto aprueba antes de pasar a la Fase 1.

---

## Fase 1: Cimientos y entorno

**Objetivo:** repositorio funcionando de extremo a extremo con un endpoint de salud.

**Tareas**

- Estructura de repositorio (monorepo: `/backend`, `/frontend`, `/deploy`, `/docs`).
- Backend: servidor `chi`, configuración por variables de entorno, `slog`, manejo centralizado de errores (formato de error uniforme), healthcheck `/api/health`.
- Base de datos: contenedor PostgreSQL, `goose`, migración inicial vacía, `sqlc` configurado.
- Frontend: proyecto Angular standalone, routing con lazy loading, layout mobile-first, cliente HTTP con interceptor de errores.
- `docker-compose.yml` de desarrollo y `Makefile` con `up`, `down`, `migrate`, `test`.
- CI básico (build + tests).

**Criterio de aceptación:** `make up` levanta todo; el frontend muestra el estado de salud de la API; las pruebas de ejemplo corren con `testcontainers-go`.

---

## Fase 2: Identidad, sedes y auditoría

**Objetivo:** login, roles y alcance por sede.

**Tareas**

- Migraciones: `warehouses`, `users`, `roles`, `user_warehouses`, `refresh_tokens`, `audit_log`.
- Login, refresh, logout. Contraseñas con argon2id.
- Middleware de autenticación y autorización. Permisos como mapa rol → permisos en código y verificación de sede en cada caso de uso.
- Auditoría automática de operaciones sensibles (antes y después en JSONB, usuario, IP).
- CRUD de sedes y usuarios (solo dueño). Semilla: las tres sedes y un usuario dueño inicial.
- Angular: pantalla de login, guards, selector de sede activa, interceptor con renovación de token.

**Criterio de aceptación:** pruebas que demuestren que un usuario de Talara no puede leer ni escribir datos de Paita; los roles sin permiso de costos (Ventas y Encargado) no reciben campos de costo en consultas. El Encargado registra ingresos sin `unit_cost` y la línea queda pendiente; Dueño y Administrativo completan el costo una sola vez desde `NULL` y las correcciones quedan auditadas.

---

## Fase 3: Catálogo extensible

**Objetivo:** productos y variantes sin tablas con columnas opcionales.

**Tareas**

- Migraciones: `product_types`, `attribute_definitions`, `products`, `variants`, `variant_prices`.
- Validación de atributos contra la definición del tipo y generación de la clave canónica única.
- Perfiles de medida en el dominio:
  - Tablón: pie tablar y m³ por pieza, con pruebas unitarias de precisión (por ejemplo 2" × 8" × 10 pies = 13.33 pt).
  - Triplay: unidad plancha.
- Tipos iniciales sembrados: tablón (especie, calidad, espesor, ancho, largo) y triplay (tipo, marca, espesor mm, largo, ancho, acabado, presentación, descripción).
- Precios de venta por sede con historial.
- Angular: listado con búsqueda rápida pensada para celular, alta y edición de variantes, formulario dinámico generado desde las definiciones de atributos.

**Criterio de aceptación:** agregar un tipo de producto nuevo (por ejemplo "listón") solo con datos, sin migraciones ni cambios de frontend. Dos variantes iguales no pueden duplicarse.

---

## Fase 4: Núcleo de inventario

**Objetivo:** ingresos, salidas, ajustes, stock y kardex confiables.

**Tareas**

- Migraciones: `stock_balances`, `movement_documents`, `movement_lines`, `movement_reasons`, `min_stock`, clave de idempotencia.
- Casos de uso: ingreso, salida, ajuste, movimiento inverso (corrección). Transacción única con bloqueo ordenado.
- Stock negativo controlado según la sección 1 (configuración por sede, marca "sin stock", lista por regularizar).
- Consultas: stock por sede, consolidado, kardex por variante y sede, listado de ajustes.
- Motivos configurables con observaciones.
- Costos pendientes: ingreso de Encargado sin `unit_cost`, lista de pendientes para Dueño/Administrativo, completado único desde `NULL` con auditoría y ajuste de costo append-only.
- Angular: pantalla de stock (sede y consolidado), formulario de ingreso y salida de varias líneas optimizado para el celular, kardex, lista de costos pendientes y ajuste de costo.

**Pruebas obligatorias**

- Concurrencia: dos salidas simultáneas sobre el mismo saldo no pueden dejarlo negativo (con la opción desactivada).
- Idempotencia: repetir la misma petición no duplica el movimiento.
- Conciliación: saldo = suma de movimientos.

**Criterio de aceptación:** las pruebas anteriores pasan, el flujo de ingreso y salida se completa en pocos toques desde el celular, y un ingreso de Encargado queda con costo pendiente hasta que Dueño/Administrativo lo completa una sola vez.

---

## Fase 5: Transferencias y cortes

**Objetivo:** mover mercadería entre sedes y registrar retazos.

**Tareas**

- Transferencia `despachada → recibida` con saldo "en tránsito". Al despachar descuenta en origen; al recibir suma en destino lo recibido y registra la diferencia por línea (cantidad despachada, cantidad recibida, motivo faltante/dañado). Estados `despachada`, `recibida`, `anulada`; `anulada` solo desde `despachada` y revierte el descuento con movimiento inverso. Una transferencia `recibida` no se anula.
- Bloqueo ordenado y pruebas contra deadlocks (transferencias cruzadas simultáneas Paita ↔ Talara).
- Operación Corte: 1 salida y N ingresos en una sola transacción, con vínculo entre las líneas.
- Angular: crear transferencia, bandeja de pendientes por recibir en la sede destino, pantalla de recepción con cantidades, pantalla de corte.

**Criterio de aceptación:** pruebas de concurrencia sin deadlocks; una transferencia con diferencia deja rastro visible para el dueño.

---

## Fase 6: Carga inicial y alertas dentro de la app

**Objetivo:** dejar el sistema listo para que cada sede cargue su conteo.

**Tareas**

- Plantilla Excel/CSV con estructura fija (el dueño proporcionará los textos actuales; formatear a la plantilla).
- Importación en dos pasos: validar y mostrar vista previa con errores por fila; luego confirmar. Genera un movimiento `apertura` por sede.
- Alertas de stock mínimo por variante y sede, visibles en la app. Tabla `outbox` lista para otros canales.
- Reporte de stock mínimo y pantalla de "por regularizar".

**Criterio de aceptación:** importar un archivo con errores muestra los errores sin modificar datos; un archivo correcto deja el stock inicial de esa sede con su movimiento de apertura.

---

## Fase 7: Despliegue y endurecimiento

**Objetivo:** primera versión en producción.

**Tareas**

- Compose de producción: `caddy` (HTTPS automático, sirve Angular y hace proxy a `/api`), `api`, `db`, `backup`.
- Migraciones automáticas al arrancar la API.
- Backups diarios con `pg_dump` y envío a destino externo (por definir), con prueba de restauración documentada.
- Límite de intentos de login, cabeceras de seguridad, logs estructurados, secretos solo por variables de entorno.
- Manual corto de operación para el dueño.

**Criterio de aceptación:** restauración exitosa de un backup en un entorno limpio; una sede piloto opera una semana.

---

## Fase 8: WhatsApp (opcional, posterior al MVP)

- Adaptador de canal sobre `outbox` usando la API de WhatsApp Business (Meta).
- Requiere verificación del negocio y plantillas aprobadas. **El trámite con Meta debe iniciarse desde ya** porque puede tardar.
- Si falla el envío, no debe bloquear ni perder alertas (reintentos con backoff).

---

## Pendientes y decisiones abiertas

| #   | Pendiente                                                                                   | Responsable | Se necesita antes de |
| --- | ------------------------------------------------------------------------------------------- | ----------- | -------------------- |
| 1   | Confirmar la decisión de stock negativo (aquí se asumió Opción A).                          | Dueño       | Fase 0               |
| 2   | Confirmar Corte dentro del MVP (aquí se asumió que sí).                                     | Dueño       | Fase 0               |
| 3   | Confirmar que Ventas puede recibir transferencias de su sede.                               | Dueño       | Fase 0               |
| 4   | Confirmar ajustes sin aprobación en el MVP.                                                 | Dueño       | Fase 0               |
| 5   | Iniciar trámite con Meta para WhatsApp Business.                                            | Dueño       | Fase 8               |
| 6   | Destino de backups fuera del VPS y pérdida máxima tolerada (RPO, por ejemplo 24 h).         | Dueño       | Fase 7               |
| 7   | Proveedor y datos del VPS, dominio y correo para certificados.                              | Dueño       | Fase 7               |
| 8   | Entregar los textos actuales de inventario para formatear la plantilla de importación.      | Dueño       | Fase 6               |
| 9   | Número aproximado de variantes por sede y movimientos por día (para dimensionar índices).   | Dueño       | Fase 0               |
| 10  | Siguiente tipo de producto previsto, si ya se conoce (solo para validar la extensibilidad). | Dueño       | Opcional             |

## Reglas de trabajo para el agente

1. Una fase a la vez. Al terminar, entrega un resumen de lo hecho, las decisiones tomadas y lo que queda pendiente, y espera aprobación.
2. En la Fase 0 no escribas código de aplicación, solo documentación.
3. No agregues tecnologías ni dependencias sin justificarlas.
4. Prioriza integridad de datos y simplicidad sobre funcionalidad adicional.
5. Cada regla de negocio de la sección 1 debe tener al menos una prueba.
6. Si algo en este documento es ambiguo o se contradice, pregunta antes de decidir.
