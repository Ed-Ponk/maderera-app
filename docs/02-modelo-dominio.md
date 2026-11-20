# 02 — Modelo de dominio y datos

**Proyecto:** sistema de inventario maderero (maderera familiar, Perú)
**Fase:** 0 — Diseño técnico
**Estado:** propuesta para aprobación
**Documento relacionado:** `01-analisis-y-arquitectura.md`
**ERD:** se entrega en `02-erd.mmd` después de la aprobación de este documento.

---

## 1. Principios y convenciones

1. **Hechos, no cálculos.** La base guarda piezas, medidas nominales, precios y movimientos. Pie tablar, m³, diferencias y agregados se derivan en el dominio o en consultas.
2. **Integridad primero.** Claves foráneas, `CHECK`, índices únicos y transacciones. La lógica de negocio que no puede expresarse como `CHECK` se valida en el caso de uso y se prueba.
3. **Sin borrados físicos de entidades de negocio.** Sedes, productos, variantes, tipos, atributos, motivos y usuarios se **desactivan**. Los movimientos son inmutables en cantidad, sede, variante y motivo; `unit_cost` es el único campo completable, una sola vez y desde `NULL`, y luego solo se corrige con un ajuste de costo auditado.
4. **UUID** para entidades de negocio (`gen_random_uuid()`); `bigserial` para tablas append-only de alto volumen (`audit_log`, `outbox`, `import_batch_rows`).
5. **Tiempo** en `timestamptz` UTC. La fecha de negocio se calcula en `America/Lima` y se persiste en UTC.
6. **Dinero y medidas** en `numeric`, nunca `float`. Los atributos numéricos de variante se guardan en JSONB como **string decimal canónico** para preservar exactitud y estabilidad de la clave.
7. **Nombres de dominio en español** (`despachada`, `recibida`, `anulada`, `ingreso`, `salida`, `ajuste`), consistentes con `PLAN_FASES.md`.
8. **Sin triggers de negocio.** La integridad se concentra en el caso de uso y en restricciones declarativas. La única excepción posible es defensa en profundidad para `audit_log` (privilegios de solo `INSERT`/`SELECT`).

### 1.1 Supuesto de volumen

Se dimensiona para **menos de 5 000 variantes por sede** y **menos de 500 movimientos por día**. No se agregan índices especulativos, GIN sobre JSONB, particionado ni búsqueda full-text. Si el volumen crece 10×, se revisan los índices.

### 1.2 Unidades canónicas

| Dimensión | Unidad canónica | Uso |
| --- | --- | --- |
| Espesor y ancho de tablón | pulgada (`in`) | Medida nominal |
| Largo de tablón | pie (`ft`) | Medida nominal |
| Espesor de triplay | milímetro (`mm`) | Medida nominal |
| Largo y ancho de triplay | según definición del tipo (`mm` o `ft`) | Medida nominal |
| Stock | pieza entera | Tablón o plancha |
| Precio | unidad de precio declarada por el tipo (`price_unit`) | Tablón: soles por pie tablar; triplay: soles por plancha; extensible por tipo |
| Costo de ingreso | misma unidad de precio del tipo | Se guarda tal como se captura; el costo por pieza se deriva |

La conversión de unidades de **medida** se hace antes de guardar; en la base solo viven valores canónicos. El **precio y el costo no se convierten**: se guardan en la `price_unit` del tipo de producto, tal como se capturan.

La **unidad de venta** (pie tablar, m³, plancha) se elige en cada operación y no cambia el valor persistido. La constante `423.776` se define **una sola vez** en el dominio (`boardFootToCubicMeter`; no se duplica el literal en otros módulos) y se usa en dos direcciones: `m³ = pie tablar ÷ 423.776` para volumen y `precio por m³ = precio por pie tablar × 423.776` para precio. Cada dirección tiene su prueba unitaria.

---

## 2. Decisiones de modelado

### 2.1 Stock en tránsito

**Decisión: las líneas de transferencia son la única fuente del saldo en tránsito. No se crea una tabla de saldo en tránsito ni una sede ficticia.**

Justificación:

- El stock es por **variante y sede real** (decisión de la sección 1). Una sede ficticia “EN_TRANSITO” contaminaría permisos, reportes y conciliación.
- Al despachar, `inventory` registra una **salida** en la sede origen. Al recibir, registra una **entrada** en la sede destino. El tránsito no es stock disponible en ninguna sede; es una **transferencia pendiente**.
- Las líneas de transferencia ya contienen `cantidad_despachada` y `cantidad_recibida`. Duplicar eso en una tabla de saldo crearía dos fuentes de verdad y riesgo de divergencia.
- La conciliación por sede sigue siendo exacta: `stock_balances` de cada sede = suma de los efectos de sus movimientos. El tránsito queda fuera de `stock_balances` por definición.

Cálculo del tránsito:

```text
transito(variante) = Σ (cantidad_despachada - cantidad_recibida)
                     sobre transfer_lines de transfers con estado = 'despachada'
```

Conciliación:

1. **Por sede (invariante 9):** para cada `(variante, sede)`, `stock_balances.quantity` debe ser igual a la suma de `movement_lines` (`entrada` suma, `salida` resta). El tránsito no participa.
2. **De transferencias:** para cada transferencia `despachada`, `Σ cantidad_recibida <= Σ cantidad_despachada`; la diferencia es el tránsito pendiente y, al recibir, se registra por línea como `faltante` o `danado`.
3. **Global de negocio (opcional, para el dueño):** `stock físico en sedes + tránsito pendiente` se compara contra el flujo esperado (compras + aperturas − ventas − mermas − consumos − muestras − daños − devoluciones). Es una verificación de negocio, no un asiento de stock.

No se crea una tabla `stock_in_transit`. Si en el futuro se necesita tránsito valorizado o por ruta, se agrega como vista derivada de `transfer_lines`, no como saldo paralelo.

### 2.2 Conciliación con stock negativo permitido

**Decisión: la lista “por regularizar” se deriva de `stock_balances.quantity < 0`. No hay una tabla de déficits separada.**

- `warehouses.allow_negative_stock` (default `false`) habilita la Opción A por sede.
- Si está desactivado, el caso de uso rechaza cualquier salida que deje el saldo bajo cero. La restricción no puede ser un `CHECK` de tabla porque depende de la configuración de la sede; se valida en el caso de uso y se prueba con concurrencia.
- Si está activado, la salida se permite, la línea se marca `is_below_zero = true` y **exige observación**. La API devuelve la marca “sin stock”.
- La lista “por regularizar” es una consulta: `stock_balances` con `quantity < 0`, unida a variante y sede. Se cierra **automáticamente** cuando cualquier movimiento deja el saldo en `>= 0`; incluye un **ajuste positivo que lo deje exactamente en cero**. No se concilia el ingreso contra la salida original línea por línea: el saldo es el estado y la lista se deriva de él.
- `alerts` registra una alerta `stock_negativo` abierta por `(variante, sede)` y la resuelve cuando el saldo vuelve a `>= 0`; también se resuelve si el movimiento que lo cierra es un ajuste a cero.
- Conciliación: un saldo negativo es un saldo válido cuando la sede lo permite; la suma de movimientos también puede ser negativa, por lo que `saldo = suma de movimientos` se cumple sin casos especiales. Si aparece un saldo negativo en una sede que **no** lo permite, el job de conciliación lo reporta como violación de integridad.
- Trazabilidad: `movement_lines.is_below_zero` y `observation` permiten reconstruir qué salida dejó el faltante; el kardex muestra la secuencia completa.

### 2.3 Clave canónica de variante

**Decisión: la clave canónica es una serialización JSON determinista de los atributos normalizados de la variante, ordenados por `code`. La unicidad es `(product_type_id, canonical_key)`.**

Construcción:

1. Se toman los atributos **presentes** en la variante. Los obligatorios deben estar; los opcionales ausentes se omiten (no se rellenan con centinelas).
2. Cada atributo se valida contra `attribute_definitions` del tipo: `data_type`, `unit`/`canonical_unit`, `options` si es enum.
3. Normalización:
   - **Número:** se convierte a la unidad canónica de la definición y se serializa como string decimal sin ceros finales ni exponente. Ejemplos: `2`, `2.0` y `2.00` → `"2"`; `2.50` → `"2.5"`; `0.5` → `"0.5"`.
   - **Texto:** `trim`, colapso de espacios internos y minúsculas. No se eliminan acentos (no se agrega `unaccent`).
   - **Enum:** se compara sin distinguir mayúsculas contra `options` y se guarda la opción canónica definida.
   - **Booleano:** `"true"` / `"false"`.
4. Se ordenan las claves por `code` (no por `sort_order`, para que reordenar la UI no cambie claves).
5. Se serializa como JSON con claves ordenadas, por ejemplo:
   `{"ancho":"8","espesor":"2","largo":"10"}`.
6. Se guarda en `variants.canonical_key` y en `variants.attributes` (JSONB normalizado).

Prevención de duplicados:

- Índice único `(product_type_id, canonical_key)`: dos variantes con los mismos atributos normalizados no pueden existir, aunque pertenezcan a productos distintos del mismo tipo.
- El dominio calcula la clave **antes** de insertar y devuelve `409 conflict` si ya existe.
- El índice único es la red de seguridad ante concurrencia.
- Agregar un atributo nuevo al tipo no rompe claves existentes: la clave se construye solo con los atributos presentes. Una variante nueva que omita el atributo nuevo y coincida con una vieja será detectada como duplicada.

### 2.4 Modelo de estado y desactivación

**Decisión: patrón uniforme `is_active` + `deactivated_at` + `deactivated_by` para entidades de negocio. Nunca `DELETE`.**

Aplica a: `warehouses`, `product_types`, `attribute_definitions`, `products`, `variants`, `movement_reasons`, `users`.

Reglas:

- `is_active boolean not null default true`.
- `deactivated_at timestamptz` y `deactivated_by uuid references users(id)`.
- `CHECK ((is_active AND deactivated_at IS NULL) OR (NOT is_active AND deactivated_at IS NOT NULL))`.
- Las entidades inactivas **no se pueden usar en operaciones nuevas**; el histórico sigue visible y consultable.
- Las claves foráneas usan `ON DELETE RESTRICT`. No hay borrado físico.
- `roles` es un catálogo del sistema y no se desactiva.
- `user_warehouses` es una asignación operativa: se puede quitar, pero el cambio se audita. No representa una entidad histórica.
- Reglas de negocio recomendadas (validadas en el caso de uso):
  - No desactivar una sede con stock distinto de cero sin regularizarlo antes.
  - No desactivar una variante con stock distinto de cero sin regularizarlo antes.
  - No desactivar un tipo de producto con productos activos.
  - No desactivar un atributo usado por variantes activas sin un plan de migración de claves.

### 2.5 Historial de precios

**Decisión: `variant_prices` con vigencia `valid_from`/`valid_to`. El precio actual es la fila con `valid_to IS NULL`.**

- Un precio se define por `(variant_id, warehouse_id)` y se expresa en la `price_unit` del tipo de producto.
- Precio nuevo: en una transacción, se cierra el actual (`valid_to = now()`) y se inserta el nuevo (`valid_from = now()`, `valid_to = NULL`).
- Precio actual en **una sola consulta**:
  `SELECT price FROM variant_prices WHERE variant_id = $1 AND warehouse_id = $2 AND valid_to IS NULL`.
- Índice único parcial `(variant_id, warehouse_id) WHERE valid_to IS NULL` garantiza un solo precio vigente.
- Restricción de exclusión `tstzrange(valid_from, valid_to, '[)')` para impedir solapamientos históricos. Requiere `btree_gist`, que se crea por migración con `CREATE EXTENSION IF NOT EXISTS btree_gist;`. La imagen oficial `postgres:16` —la misma que usan Compose y `testcontainers-go`— incluye el módulo contrib, así que la extensión está disponible en desarrollo, pruebas y producción.
- Precios con fecha futura quedan **fuera del MVP**: el precio nuevo rige al confirmarse. Si se necesita programación futura, se cambia la consulta a `valid_from <= now() AND (valid_to IS NULL OR valid_to > now())` y se ajusta el índice.
- Historial: `ORDER BY valid_from DESC`.

**Decisión:** cada tipo de producto declara su `price_unit`. `variant_prices.price` se guarda en esa unidad, tal como se captura, sin conversión ni pérdida de precisión. Tablón: `price_unit = 'pie_tablar'`; triplay: `price_unit = 'plancha'`. La unidad de precio es inmutable una vez que el tipo tiene variantes o precios. El precio por m³ del tablón se deriva con la dirección de precio: `precio por m³ = precio por pie tablar × 423.776` (no se divide). La unidad de venta (pie tablar, m³, plancha) se elige por operación y no altera el precio persistido.

### 2.6 Idempotencia

**Decisión: tabla genérica `idempotency_keys`, alcance `(user_id, operation, key)`, retención 30 días.**

- `operation` identifica la operación de negocio: `movement.ingreso`, `movement.salida`, `movement.ajuste`, `movement.inverso`, `movement.corte`, `transfer.despachar`, `transfer.recibir`, `transfer.anular`, `import.confirmar`.
- `key` la genera el cliente (UUID) y viaja en `Idempotency-Key`.
- `request_hash` (SHA-256 del cuerpo canónico) detecta el mismo key con payload distinto → `409 idempotency_key_reused`.
- Al inicio de la transacción, **antes de leer la clave y antes de los locks de saldo**, se toma `pg_advisory_xact_lock(hashtextextended(user_id || ':' || operation || ':' || key, 0))`. El lock se libera con el commit o el rollback.
- Con el lock tomado se lee la fila existente. Si el `request_hash` coincide, se reproduce la respuesta; si no coincide, se rechaza. Si no existe, se ejecuta la operación.
- La fila se inserta en la **misma transacción** de la operación, con la respuesta exitosa ya serializada, antes del commit. Si la transacción falla, no queda rastro y el reintento puede ejecutar.
- Dos peticiones concurrentes con la misma clave: la segunda espera el lock; cuando la primera confirma, la segunda lee la fila completa y hace replay. Si la primera falla, la segunda ejecuta. Nunca hay dos movimientos.
- La restricción única `(user_id, operation, key)` es la red de seguridad; el advisory lock evita la colisión.
- `resource_type`/`resource_id` permiten rastrear qué entidad creó la operación.
- Retención: **30 días**. Un job diario elimina `expires_at < now()`. Con <500 movimientos/día, el volumen es despreciable.
- Se exige en todas las operaciones críticas (las que crean movimientos, transferencias o confirman importaciones). No se exige en lecturas ni CRUD simple.

### 2.7 Corte, anulación de transferencia y movimiento inverso

**Corte:**

- Un único `movement_documents` de `type = 'corte'` en la sede donde se realiza.
- Contiene **1 línea de salida** (la pieza original) y **N líneas de entrada** (los retazos).
- `movement_documents.cut_id` es el identificador del corte (UUID), único y no nulo solo para `type = 'corte'`.
- Cada línea de entrada tiene `parent_line_id` apuntando a la línea de salida, lo que deja explícito el vínculo 1 → N.
- Las variantes de retazo se resuelven o crean en `catalog` dentro de la misma transacción; `inventory` aplica todos los efectos y actualiza los saldos.
- La suma del volumen derivado de las entradas no puede superar la de la salida: pie tablar/m³ para tablón y área m² para triplay. Si la supera, `cut_volume_exceeded`.
- Si la suma de entradas es menor, la diferencia se registra como merma con motivo (`waste_reason_id`) y observación si el motivo la exige (`waste_observation`). No bloquea el corte. La cantidad de merma se deriva de las líneas y no se persiste.
- Sin tolerancia en el MVP: cualquier ganancia de volumen/área se rechaza; la pérdida se registra exacta.
- El documento es inmutable; una corrección se hace con un movimiento inverso.

**Anulación de transferencia:**

- Solo desde `despachada`. Una transferencia `recibida` no se anula.
- Crea un `movement_documents` de `type = 'inverso'` en la sede origen, con `reversal_of_document_id = transfers.dispatch_document_id`, `source_type = 'transfer'` y `source_id = transfers.id`.
- Sus líneas invierten el efecto del despacho (entrada por la cantidad despachada).
- `transfers.status = 'anulada'`, `cancel_document_id` apunta al documento inverso y `cancelled_by`/`cancelled_at` quedan registrados.
- Permisos: dueño, administrativo o encargado de la sede origen.

**Movimiento inverso general:**

- `movement_documents.type = 'inverso'`, `reversal_of_document_id` obligatorio.
- Cada línea inversa referencia la línea original en `reversal_of_line_id` y usa la dirección opuesta con la misma cantidad.
- El documento original nunca se edita ni se borra.
- Un inverso no se revierte con otro inverso; se crea una corrección nueva. Esta regla se valida en el dominio.

### 2.8 Preparación para aprobación y futuras fuentes

**Decisión: `movement_documents.source_type` + `source_id` como vínculo polimórfico, sin `CHECK` cerrado sobre los valores.**

- Valores previstos: `manual`, `transfer`, `cut`, `import`, `adjustment_request`, `purchase`, `sale`, `return`.
- `source_type = 'manual'` ⇒ `source_id IS NULL`. Cualquier otro valor ⇒ `source_id IS NOT NULL`.
- No hay FK sobre `source_id` porque es polimórfico. La integridad de las fuentes conocidas se refuerza desde el otro lado:
  - `transfers.dispatch_document_id`, `receive_document_id`, `cancel_document_id` → FK a `movement_documents`.
  - `import_batches.movement_document_id` → FK a `movement_documents`.
  - `cut_id` vive en el propio documento de corte.
- **Aprobación de ajustes:** en el MVP el ajuste es inmediato y se guarda como `type = 'ajuste'`, `source_type = 'manual'`. Cuando se agregue aprobación, se crea una tabla `adjustment_requests` y los ajustes aprobados se guardan con `source_type = 'adjustment_request'`, `source_id = request.id`. Los ajustes existentes **no se migran**: siguen siendo `manual`.
- **Compras, ventas y devoluciones:** se agregan tablas propias y se vinculan con `source_type = 'purchase' | 'sale' | 'return'` y `source_id`. No se altera `movement_documents`.
- `movement_documents.reference` guarda la referencia libre de la venta (cliente o N° de guía). `supplier` guarda el proveedor textual del ingreso.

### 2.9 Costo pendiente y ajuste de costo

**Decisión: el Encargado registra ingresos sin `unit_cost`; el costo queda pendiente y se completa una sola vez en la tabla desacoplada `movement_line_costs` (append-only), nunca mediante `UPDATE` sobre `movement_lines`. Las correcciones posteriores son un ajuste de costo append-only, nunca una edición de la línea.**

- **Definición estricta de costo pendiente (decisión ratificada en Entrega 4B):** una línea de ingreso se considera pendiente de costo si y solo si pertenece a un documento `document_type = 'ingreso'`, no ha sido revertida (`reversal_of_id IS NULL`), no es un documento de anulación y no cuenta con registro en `movement_line_costs` (evaluado vía anti-join `LEFT JOIN movement_line_costs mlc ON mlc.line_id = ml.id WHERE mlc.line_id IS NULL`). Ajustes, cortes, aperturas y recepciones de transferencia quedan **formalmente excluidos** de la bandeja de costos pendientes: las aperturas se gestionan en su propia vista dedicada (*"Apertura sin costo"* en Fase 6) para no saturar la bandeja comercial, y los ingresos anulados quedan descartados contablemente para no costear transacciones sin efecto.
- **Obligatoriedad vs opcionalidad de costo:** **PENDIENTE DE DECISIÓN DEL DUEÑO**. Se encuentra en evaluación si el costo unitario en el ingreso registrado por Dueño y Administrativo debe ser estrictamente obligatorio (rechazando ingresos sin costo para estos roles) u opcional (permitiendo ingreso sin costo y derivándolo a la bandeja de pendientes para costeo diferido). En la implementación técnica actual de la Entrega 4B se soporta el costo opcional para Dueño/Admin a fin de no bloquear la operación diferida, pero la regla de negocio final queda sujeta a ratificación formal del Dueño. Por el contrario, para el Encargado de Almacén la regla sí es definitiva: está **terminantemente prohibido** registrar o enviar costos (cualquier intento provoca el rechazo total de la solicitud con `422 unit_cost_not_allowed`). El ingreso físico habitual del Encargado omite el costo y deja la línea como pendiente de costeo por diseño.
- `cost_pending` es un valor **derivado** mediante anti-join: no existe la columna `cost_pending` ni `unit_cost` en `movement_lines`.
- Dueño y Administrativo ven la lista de costos pendientes (`GET /api/v1/inventory/pending-costs`) y completan el costo una sola vez mediante `POST /api/v1/inventory/movement-lines/{line_id}/cost`. La operación exige el permiso `completar_costos` y respeta el alcance por sede (`user_warehouses` para Administrativo; Dueño opera todas). Inserta en `movement_line_costs` y registra `audit_log` con usuario, fecha, `old_data = NULL` y `new_data = {"unit_cost": "..."}`.
- Si la línea ya tiene costo, completar de nuevo devuelve `409 cost_already_completed`; no se sobrescribe.
- La cantidad, la sede, la variante y el motivo de una línea nunca se editan. El costo completado tampoco se edita en el lugar.
- Una corrección posterior se registra en `movement_line_cost_adjustments` (append-only) con costo anterior, costo nuevo, motivo, observación, usuario y fecha. El costo efectivo es el último ajuste; si no hay ajustes, es el valor en `movement_line_costs`.
- El ajuste de costo no cambia stock y no crea un movimiento. Requiere el permiso `ajustar_costos`.
- **Costo en transferencias por referencia:** la línea de transferencia (`transfer_lines.source_movement_line_id`) y la línea de entrada de la recepción (`movement_lines.source_entry_line_id`) guardan una referencia directa a la línea de ingreso de origen. El costo de la transferencia y de la recepción se **resuelve por referencia**, no clonando un valor estático desconectado ni dejando un `NULL` propio huérfano. De este modo, cuando Dueño o Administrativo completa el costo en el ingreso original (o si se registra un ajuste de costo posterior), el costo efectivo queda inmediatamente resuelto para toda la cadena (origen, tránsito y recepción en destino).
- **Limitación documentada de transferencias:** si en la sede origen no existía ningún ingreso previo ni apertura con costo para esa variante (p. ej. stock nacido de un ajuste manual sin costo), `source_movement_line_id` queda `NULL` y el costo permanece `NULL` sin generar un pendiente (no es un ingreso de proveedor). En los reportes de valorización, dicha mercadería se computa como "sin costo de referencia".
- **Aperturas y restricción temporal `ErrCostOnlyForIngress`:** La restricción actual que limita el completado de costos exclusivamente a líneas de `document_type = 'ingreso'` es temporal para las Fases 4 y 5. En la Fase 6 (Importaciones y migración de saldos iniciales), los saldos de apertura histórica contarán con la vista y flujo dedicado *"Apertura sin costo"* (`/inventario/aperturas-sin-costo`) para permitir su valorización inicial sin contaminar la bandeja operativa de compras de proveedores.

### 2.10 Índices y justificación con el volumen

| Tabla | Índice | Motivo |
| --- | --- | --- |
| `stock_balances` | PK `(variant_id, warehouse_id)` | Bloqueo y lectura por variante+sede; orden de lock |
| `stock_balances` | `(warehouse_id)` | Listado de stock por sede |
| `movement_documents` | `(warehouse_id, movement_date)` | Kardex y listados por sede y fecha |
| `movement_documents` | `(movement_date)` | Consolidado del dueño por rango de fechas |
| `movement_documents` | `(source_type, source_id)` | Vínculo con transferencia, corte, importación o fuente futura |
| `movement_documents` | parcial `(reversal_of_document_id)` | Correcciones y anulaciones |
| `movement_documents` | único parcial `(cut_id)` | Agrupación de corte |
| `movement_lines` | único `(document_id, line_number)` | Orden y unicidad de líneas |
| `movement_lines` | `(seq)` | Orden secuencial y paginación por cursor monótono |
| `movement_lines` | `(variant_id)` | Kardex por variante |
| `movement_lines` | parcial `(parent_line_id)` / `(reversal_of_line_id)` | Vínculos de corte e inverso |
| `movement_lines` | *(Nota sobre índice parcial de costos pendientes)* | El índice parcial original `WHERE unit_cost IS NULL` **no aplica** porque `movement_lines` no contiene `unit_cost` (trasladado a `movement_line_costs` por inmutabilidad append-only) y PostgreSQL no soporta subconsultas en predicados de índices parciales. La consulta de pendientes se resuelve con `idx_movement_lines_seq` y anti-join indexado con `movement_line_costs`. |
| `movement_line_costs` | único `(line_id)` | Garantiza que cada línea de ingreso se costee una sola vez y acelera el anti-join de pendientes |
| `transfers` | `(destination_warehouse_id, status)` | Bandeja de pendientes por recibir |
| `transfers` | `(origin_warehouse_id, status)` | Transferencias por sede origen |
| `transfers` | `(status, dispatched_at)` | Listados operativos |
| `transfer_lines` | `(variant_id)` | Historial por variante |
| `variant_prices` | único parcial `(variant_id, warehouse_id) WHERE valid_to IS NULL` | Precio actual en una consulta |
| `variant_prices` | `(variant_id, warehouse_id, valid_from DESC)` | Historial de precios |
| `variant_prices` | exclusión `tstzrange` | Evitar solapamientos |
| `idempotency_keys` | único `(user_id, operation, key)` | Replay idempotente |
| `idempotency_keys` | `(expires_at)` | Limpieza |
| `alerts` | `(status, created_at)` | Bandeja de alertas abiertas |
| `alerts` | `(warehouse_id, status)` | Alertas por sede |
| `outbox` | parcial `(status, available_at)` | Polling del worker |
| `audit_log` | `(occurred_at DESC)` | Listado cronológico |
| `audit_log` | `(entity_type, entity_id, occurred_at DESC)` | Historia por entidad |
| `audit_log` | `(actor_user_id, occurred_at DESC)` | Historia por usuario |

No se indexan tablas pequeñas (`roles`, `warehouses`, `product_types`, `users` salvo email). No se usa GIN sobre `variants.attributes` porque el volumen no lo justifica.

---

## 3. Especificación de tablas

Convenciones de las tablas:

- `uuid` = identificador UUID generado con `gen_random_uuid()`.
- `timestamptz` = instante UTC.
- `numeric(p,s)` = valor exacto.
- “Soft delete” = `is_active`, `deactivated_at`, `deactivated_by` con el `CHECK` descrito en 2.4.
- Todas las FK usan `ON DELETE RESTRICT` salvo `import_batch_rows` (`ON DELETE CASCADE`).

### 3.1 `roles`

Catálogo fijo de roles. Los permisos viven en código, no en la base.

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK, default `gen_random_uuid()` |
| `code` | `text` | `NOT NULL`, `UNIQUE`, `CHECK (code IN ('dueno','administrativo','ventas','encargado'))` |
| `name` | `text` | `NOT NULL` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

Sin soft delete: es un catálogo del sistema. Un usuario tiene **un rol** en el MVP (supuesto). Si se necesita más de uno, se agrega `user_roles` sin tocar `users`.

### 3.2 `users`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `role_id` | `uuid` | `NOT NULL`, FK `roles(id)` |
| `email` | `text` | `NOT NULL`; único por `lower(email)` |
| `full_name` | `text` | `NOT NULL` |
| `password_hash` | `text` | `NOT NULL` (argon2id encoded) |
| `is_active` | `boolean` | `NOT NULL DEFAULT true` |
| `deactivated_at` | `timestamptz` | Soft delete |
| `deactivated_by` | `uuid` | FK `users(id)` |
| `last_login_at` | `timestamptz` | |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `CHECK ((is_active AND deactivated_at IS NULL) OR (NOT is_active AND deactivated_at IS NOT NULL))`.
- Índice único `lower(email)`.
- Sin índice extra por `role_id`: la tabla tiene 1–5 filas.

### 3.3 `user_warehouses`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `user_id` | `uuid` | FK `users(id)`, PK compuesta |
| `warehouse_id` | `uuid` | FK `warehouses(id)`, PK compuesta |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- PK `(user_id, warehouse_id)`.
- Índice `(warehouse_id)` para “usuarios de esta sede”.
- Es una asignación operativa; se puede quitar con auditoría. No es una entidad histórica.

### 3.4 `warehouses`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `code` | `text` | `NOT NULL`, `UNIQUE` (p. ej. `PAITA`, `CHICLAYO`, `TALARA`) |
| `name` | `text` | `NOT NULL` |
| `address` | `text` | |
| `allow_negative_stock` | `boolean` | `NOT NULL DEFAULT false` |
| `is_active` | `boolean` | `NOT NULL DEFAULT true` |
| `deactivated_at` | `timestamptz` | Soft delete |
| `deactivated_by` | `uuid` | FK `users(id)` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `CHECK ((is_active AND deactivated_at IS NULL) OR (NOT is_active AND deactivated_at IS NOT NULL))`.
- Agregar una sede es solo un `INSERT`; no requiere cambios de código.
- Semilla: las tres sedes con `allow_negative_stock = false`.

### 3.5 `refresh_tokens`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK (selector del token) |
| `user_id` | `uuid` | `NOT NULL`, FK `users(id)` |
| `token_hash` | `text` | `NOT NULL` (argon2id del secreto) |
| `expires_at` | `timestamptz` | `NOT NULL` |
| `revoked_at` | `timestamptz` | |
| `replaced_by_token_id` | `uuid` | FK `refresh_tokens(id)` |
| `ip` | `inet` | |
| `user_agent` | `text` | |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `CHECK (expires_at > created_at)`.
- Índice `(user_id, expires_at)` para revocar sesiones y limpiar.
- Rotación: al usar un refresh, se revoca y se crea el siguiente; `replaced_by_token_id` deja la cadena. El reuso de un token revocado invalida la familia (se revoca en cascada).

### 3.6 `product_types`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `varchar(64)` | PK natural (`tablon`, `triplay`, `liston`, …) |
| `name` | `varchar(255)` | `NOT NULL` |
| `description` | `text` | Documentación contextual del perfil de medida |
| `measure_profile` | `varchar(64)` | `NOT NULL`, `CHECK (measure_profile IN ('pie_tablar','plancha','linear_piece'))` |
| `price_unit` | `varchar(32)` | `NOT NULL`, `CHECK (price_unit IN ('pie_tablar','plancha','pieza','m3','m2','kg','litro'))` |
| `is_active` | `boolean` | `NOT NULL DEFAULT true` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `id` es la clave primaria natural e inmutable (reemplaza el par artificial `uuid id` + `code`).
- `measure_profile` define el perfil de cálculo en el dominio (documento 03).
- `pie_tablar`: usa códigos `espesor`, `ancho`, `largo`.
- `plancha`: usa códigos `espesor_mm`, `largo`, `ancho`; la unidad base de stock es la plancha.
- `price_unit` declara la unidad en la que se capturan el precio y el costo del tipo: `pie_tablar` (el m³ se deriva), `plancha`, `pieza`, `m3`, `m2`, `kg` o `litro`.
- `price_unit` es inmutable una vez que el tipo tiene variantes o precios; cambiarlo requiere un plan de migración.
- Semilla: `tablon` (`measure_profile = 'pie_tablar'`, `price_unit = 'pie_tablar'`) y `triplay` (`measure_profile = 'plancha'`, `price_unit = 'plancha'`).

### 3.7 `attribute_definitions`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `product_type_id` | `varchar(64)` | `NOT NULL`, FK `product_types(id) ON DELETE RESTRICT` |
| `code` | `varchar(64)` | `NOT NULL` |
| `label` | `varchar(255)` | `NOT NULL` |
| `data_type` | `varchar(32)` | `NOT NULL`, `CHECK (data_type IN ('texto','numero','enum'))` |
| `unit` | `varchar(32)` | `CHECK (unit IN ('in','ft','mm','cm','m'))` |
| `canonical_unit` | `varchar(32)` | `CHECK (canonical_unit IN ('in','ft','mm','cm','m'))` |
| `options` | `jsonb` | Opciones para `enum` |
| `is_required` | `boolean` | `NOT NULL DEFAULT false` |
| `sort_order` | `integer` | `NOT NULL DEFAULT 0`, `CHECK (sort_order >= 0)` |
| `is_active` | `boolean` | `NOT NULL DEFAULT true` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `UNIQUE (product_type_id, code)`.
- `CHECK (data_type <> 'numero' OR canonical_unit IS NOT NULL)`.
- `CHECK (data_type = 'enum' OR options IS NULL)`.
- `CHECK (data_type <> 'enum' OR (options IS NOT NULL AND jsonb_typeof(options) = 'array'))`.
- `CHECK (unit IS NULL OR data_type = 'numero')`.
- Conversión a unidad canónica: al persistir una variante, si el atributo declara `unit` distinto a `canonical_unit`, el valor se convierte de forma exacta en dominio racional (ej. 50.8 mm → 2 in) antes de conformar el `canonical_key`.
- `sort_order` es solo para UI; la clave canónica ordena por `code`.
- Semilla tablón: `especie` (texto), `calidad` (enum), `espesor` (numero, `in`, canonical `in`), `ancho` (numero, `in`, canonical `in`), `largo` (numero, `ft`, canonical `ft`).
- Semilla triplay: `tipo` (texto), `marca` (texto), `espesor_mm` (numero, `mm`, canonical `mm`), `largo` (numero, `m`, canonical `m`), `ancho` (numero, `m`, canonical `m`), `acabado` (texto), `presentacion` (texto), `descripcion` (texto).

### 3.8 `products`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `product_type_id` | `varchar(64)` | `NOT NULL`, FK `product_types(id)` |
| `code` | `varchar(64)` | `NOT NULL`, `UNIQUE` |
| `name` | `varchar(255)` | `NOT NULL` |
| `description` | `text` | |
| `is_active` | `boolean` | `NOT NULL DEFAULT true` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `UNIQUE (id, product_type_id)` para permitir la FK compuesta desde `variants`.
- Índice `(product_type_id)` para listar productos por tipo.
- Auditoría de desactivación en `audit_logs`.

### 3.9 `variants`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `product_id` | `uuid` | `NOT NULL` |
| `product_type_id` | `varchar(64)` | `NOT NULL` |
| `attributes` | `jsonb` | `NOT NULL`, `CHECK (jsonb_typeof(attributes) = 'object')` |
| `canonical_key` | `varchar(255)` | `NOT NULL`, `CHECK (length(canonical_key) > 0)` |
| `is_active` | `boolean` | `NOT NULL DEFAULT true` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- FK compuesta `(product_id, product_type_id)` → `products(id, product_type_id)`.
- `UNIQUE (product_type_id, canonical_key)`.
- Sin columna `sku`: la identidad única de la variante está 100% determinada por su tipo de producto y clave canónica de atributos normalizados.
- Índice `(product_id)` para listar variantes de un producto.
- No hay columnas de espesor, ancho, largo ni volumen: las medidas viven **solo** en `attributes`. El perfil de medida del tipo sabe qué códigos leer.
- Los valores numéricos en `attributes` son strings decimales canónicos.
- Auditoría de desactivación en `audit_logs`.

### 3.10 `variant_prices`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `variant_id` | `uuid` | `NOT NULL`, FK `variants(id)` |
| `warehouse_id` | `uuid` | `NOT NULL`, FK `warehouses(id)` |
| `price_pen` | `numeric(12,4)` | `NOT NULL`, `CHECK (price_pen >= 0)` — en la `price_unit` del tipo |
| `valid_from` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `valid_to` | `timestamptz` | |
| `created_by` | `uuid` | `NOT NULL`, FK `users(id) ON DELETE RESTRICT` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `CHECK (valid_to IS NULL OR valid_to > valid_from)`.
- Índice único parcial `(variant_id, warehouse_id) WHERE valid_to IS NULL`.
- Restricción de exclusión con `btree_gist`:
  `EXCLUDE USING gist (variant_id WITH =, warehouse_id WITH =, tstzrange(valid_from, valid_to, '[)') WITH &&)`.
- La extensión se crea en la migración inicial (`CREATE EXTENSION IF NOT EXISTS btree_gist;`); la imagen `postgres:16` de Compose y la de `testcontainers-go` incluyen el módulo contrib.
- Índice `(variant_id, warehouse_id, valid_from DESC)` para historial.
- El precio se guarda en Soles (`price_pen`) y en la `price_unit` del tipo de producto, tal como se captura, sin conversión.
- La unidad no se duplica en la fila: se obtiene de `product_types.price_unit`, que es inmutable una vez que el tipo tiene variantes o precios.
- Historial continuo sin soft delete: un precio se cierra fijando `valid_to`, nunca se borra.

### 3.10.1 Desviaciones Aceptadas de la Etapa A (Catálogo)

En el cierre de la Etapa A del catálogo (migración `00003_catalog_schema.sql`), se acordaron y formalizaron las siguientes desviaciones respecto al borrador conceptual original de este documento:

1. **`id` natural en `product_types`:** Se utiliza `id VARCHAR(64)` como clave primaria natural (ej. `'tablon'`, `'triplay'`, `'liston'`), eliminando la columna redundante `code` y evitando UUIDs sintéticos innecesarios para tipos canónicos del negocio.
2. **`price_pen` en lugar de `price` genérico:** La columna de `variant_prices` se nombra explícitamente `price_pen NUMERIC(12,4)` para tipificar la moneda de curso legal (PEN) a nivel de esquema físico.
3. **`description` en `product_types`:** Se añade columna `description TEXT` para proveer contexto operativo sobre cada perfil de medida en interfaces administrativas.
4. **Sin tipo `booleano` en `attribute_definitions.data_type`:** Los tipos permitidos son estrictamente `'texto'`, `'numero'` y `'enum'`. Los atributos del negocio maderero no requieren banderas booleanas (se modelan como enums para claridad y extensibilidad).
5. **Sin columnas `deactivated_at`/`deactivated_by` directas en catálogo:** Las tablas de catálogo (`product_types`, `attribute_definitions`, `products`, `variants`) mantienen `is_active BOOLEAN NOT NULL DEFAULT true`. Toda la auditoría de desactivación (quién desactivó, cuándo y desde qué IP) se registra y consulta de manera uniforme en la tabla `audit_logs`.
6. **Eliminación definitiva de `variants.sku`:** La clave única e inmutable de una variante es `(product_type_id, canonical_key)`. El campo artificial `sku` fue retirado para garantizar que cualquier tipo nuevo de producto se configure exclusivamente mediante datos y atributos, sin algoritmos de generación de SKU rígidos o acoplados.
7. **`variant_prices.created_by NOT NULL` y `ON DELETE RESTRICT`:** Garantiza trazabilidad inmutable y obligatoria sobre el usuario que fijó cada tarifa.
8. **`attribute_definitions.product_type_id ON DELETE RESTRICT`:** Previene la eliminación accidental en cascada de definiciones de atributos que estructuran el catálogo.

### 3.11 `movement_reasons`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `code` | `text` | `NOT NULL`, `UNIQUE` |
| `name` | `text` | `NOT NULL` |
| `kind` | `text` | `NOT NULL`, `CHECK (kind IN ('entrada','salida','ajuste'))` |
| `requires_observation` | `boolean` | `NOT NULL DEFAULT false` |
| `is_active` | `boolean` | `NOT NULL DEFAULT true` |
| `deactivated_at` | `timestamptz` | Soft delete |
| `deactivated_by` | `uuid` | FK `users(id)` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- Semilla de salida: `venta`, `merma`, `consumo_interno`, `muestra`, `dano`, `devolucion_proveedor`.
- Semilla de entrada: `compra`, `apertura`, `devolucion_cliente`.
- Semilla de ajuste: `ajuste_positivo`, `ajuste_negativo`.
- `requires_observation = true` para `merma`, `muestra`, `dano`, `devolucion_proveedor`.
- Soft delete; los movimientos históricos mantienen `reason_id`.

### 3.12 `movement_documents`

Cabecera inmutable de un movimiento.

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `type` | `text` | `NOT NULL`, `CHECK (type IN ('ingreso','salida','ajuste','apertura','corte','inverso','transferencia_despacho','transferencia_recepcion','transferencia_anulacion'))` |
| `warehouse_id` | `uuid` | `NOT NULL`, FK `warehouses(id)` |
| `movement_date` | `timestamptz` | `NOT NULL` — inicio del día de Lima, persistido UTC |
| `created_by` | `uuid` | `NOT NULL`, FK `users(id)` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `observation` | `text` | Obligatoria en stock negativo y ajustes (dominio) |
| `reference` | `text` | Referencia libre (cliente o N° de guía) |
| `supplier` | `text` | Proveedor textual del ingreso |
| `source_type` | `text` | `NOT NULL DEFAULT 'manual'` |
| `source_id` | `uuid` | |
| `reversal_of_document_id` | `uuid` | FK `movement_documents(id)` |
| `cut_id` | `uuid` | Identificador del corte |
| `waste_reason_id` | `uuid` | FK `movement_reasons(id)` — solo `type = 'corte'`; obligatorio si hay merma |
| `waste_observation` | `text` | Solo `type = 'corte'`; obligatoria si el motivo lo exige |

- `CHECK ((source_type = 'manual' AND source_id IS NULL) OR (source_type <> 'manual' AND source_id IS NOT NULL))`.
- `CHECK ((type = 'corte' AND cut_id IS NOT NULL) OR (type <> 'corte' AND cut_id IS NULL))`.
- `CHECK ((type = 'inverso' AND reversal_of_document_id IS NOT NULL) OR (type <> 'inverso' AND reversal_of_document_id IS NULL))`.
- `CHECK (reversal_of_document_id IS NULL OR reversal_of_document_id <> id)`.
- `CHECK (supplier IS NULL OR type IN ('ingreso','apertura'))`.
- `CHECK (waste_reason_id IS NULL OR type = 'corte')`.
- `CHECK (waste_observation IS NULL OR (type = 'corte' AND waste_reason_id IS NOT NULL))`.
- Si el corte tiene merma (`entradas < salida`), `waste_reason_id` es obligatorio y `waste_observation` también si el motivo lo exige. La cantidad de merma no se guarda: se deriva de las líneas.
- Índice único parcial `(cut_id) WHERE cut_id IS NOT NULL`.
- Índices de la sección 2.9.
- Inmutable: sin `UPDATE`/`DELETE` desde la aplicación; correcciones solo con `type = 'inverso'`.

### 3.13 `movement_lines`

Líneas inmutables del movimiento en cantidad, sede, variante y motivo. `unit_cost` es el único campo completable, una sola vez y desde `NULL`; después solo se corrige con `movement_line_cost_adjustments`.

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `document_id` | `uuid` | `NOT NULL`, FK `movement_documents(id)` |
| `document_type` | `text` | `NOT NULL`, `CHECK (document_type IN ('ingreso','salida','ajuste','apertura','corte','inverso'))` — FK compuesta `(document_id, document_type)` con `movement_documents(id, type)` |
| `line_number` | `integer` | `NOT NULL`, `CHECK (line_number > 0)` |
| `variant_id` | `uuid` | `NOT NULL`, FK `variants(id)` |
| `direction` | `text` | `NOT NULL`, `CHECK (direction IN ('entrada','salida'))` |
| `quantity` | `integer` | `NOT NULL`, `CHECK (quantity > 0)` — unidad base de stock (pieza o plancha) |
| `unit_cost` | `numeric(14,4)` | `CHECK (unit_cost IS NULL OR unit_cost >= 0)` — en la `price_unit` del tipo; solo líneas de entrada; `NULL` en ingreso = costo pendiente |
| `source_entry_line_id` | `uuid` | FK `movement_lines(id)` — referencia al ingreso original en líneas de recepción de transferencia |
| `reason_id` | `uuid` | FK `movement_reasons(id)` |
| `observation` | `text` | Obligatoria si `is_below_zero` |
| `is_below_zero` | `boolean` | `NOT NULL DEFAULT false` |
| `parent_line_id` | `uuid` | FK `movement_lines(id)` — salida original del corte |
| `reversal_of_line_id` | `uuid` | FK `movement_lines(id)` — línea original del inverso |

- `UNIQUE (document_id, line_number)`.
- `CONSTRAINT fk_movement_lines_document FOREIGN KEY (document_id, document_type) REFERENCES movement_documents(id, type)`.
- `CHECK (is_below_zero = false OR observation IS NOT NULL)`.
- `CHECK (unit_cost IS NULL OR direction = 'entrada')`.
- `CHECK (parent_line_id IS NULL OR parent_line_id <> id)`.
- `CHECK (reversal_of_line_id IS NULL OR reversal_of_line_id <> id)`.
- `CHECK (source_entry_line_id IS NULL OR source_entry_line_id <> id)`.
- Índices: `(variant_id)`, únicos por documento, parciales por `parent_line_id`, `reversal_of_line_id`, `source_entry_line_id`, costos pendientes: `idx_movement_lines_pending_cost (document_id, variant_id) WHERE document_type = 'ingreso' AND unit_cost IS NULL AND direction = 'entrada' AND source_entry_line_id IS NULL`, y aperturas sin costo: `idx_movement_lines_opening_no_cost (document_id, variant_id) WHERE document_type = 'apertura' AND unit_cost IS NULL AND direction = 'entrada'`.
- No hay columnas de pie tablar ni m³.
- `quantity` está en la unidad base de stock (pieza o plancha).
- `unit_cost` se guarda en la `price_unit` del tipo, tal como se captura. El costo por pieza se deriva en el dominio; el total de la línea también es derivado.
- `unit_cost` es obligatorio en líneas de `ingreso` de Dueño/Administrativo; en `ingreso` de Encargado se omite y queda `NULL` (costo pendiente). Es opcional en `apertura` (si queda `NULL`, es completable una vez desde la vista separada "Apertura sin costo"), `ajuste` y `corte`. En `recepcion` de transferencia no se digita ni clona como estático: se resuelve por referencia dinámica a través de `source_entry_line_id`.
- **Costo pendiente es estrictamente:** `document_type = 'ingreso' AND unit_cost IS NULL AND direction = 'entrada' AND source_entry_line_id IS NULL`. Ajustes, cortes, aperturas y recepciones no entran en la bandeja de ingresos pendientes.
- `unit_cost` se completa una sola vez desde `NULL`, con `UPDATE ... WHERE unit_cost IS NULL`; si la fila ya tiene costo, la operación devuelve `cost_already_completed`. La corrección posterior se registra en `movement_line_cost_adjustments`.

### 3.13.1 `movement_line_cost_adjustments`

Ajustes append-only del costo de una línea de entrada ya costeada. No modifican `movement_lines.unit_cost`.

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `movement_line_id` | `uuid` | `NOT NULL`, FK `movement_lines(id)` |
| `old_unit_cost` | `numeric(14,4)` | `NOT NULL`, `CHECK (old_unit_cost >= 0)` |
| `new_unit_cost` | `numeric(14,4)` | `NOT NULL`, `CHECK (new_unit_cost >= 0)` |
| `reason` | `text` | `NOT NULL` |
| `observation` | `text` | `NOT NULL` |
| `created_by` | `uuid` | `NOT NULL`, FK `users(id)` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `request_id` | `text` | |

- `CHECK (old_unit_cost <> new_unit_cost)`.
- Índice `(movement_line_id, created_at DESC, id DESC)`.
- Append-only: el rol de la aplicación solo tiene `INSERT` y `SELECT`.
- Solo se permite sobre líneas de entrada con `unit_cost IS NOT NULL`; si la línea sigue pendiente, primero se completa.
- El costo efectivo de la línea es `new_unit_cost` del último ajuste por `(created_at, id)`; si no hay ajustes, es `movement_lines.unit_cost`.
- No cambia stock ni crea movimientos. La auditoría guarda el antes/después en `audit_log` con la acción `movement_line.cost_adjusted`.
- La recepción de transferencia hereda el costo del despacho y no se ajusta por esta vía.

### 3.13.2 Desviaciones Aceptadas de la Fase 4 (Inventario y Costos)

1. **Tabla append-only `movement_line_costs` en lugar de `UPDATE` sobre `movement_lines`**:
   - En el diseño conceptual original, `movement_lines.unit_cost` se completaba una sola vez mediante `UPDATE ... WHERE unit_cost IS NULL`.
   - Para garantizar inmutabilidad estricta (cero sentencias `UPDATE` en el libro mayor de movimientos `movement_lines`), la persistencia del costo unitario se desacopló a la tabla append-only `movement_line_costs (id, line_id UNIQUE FK movement_lines(id), unit_cost NUMERIC(14,4) NOT NULL, registered_by UUID NOT NULL FK users(id), created_at TIMESTAMPTZ NOT NULL)`.
   - Una línea de ingreso se considera costeada si existe su registro correspondiente en `movement_line_costs`. La bandeja de costos pendientes consulta mediante un anti-join indexado (`LEFT JOIN movement_line_costs mlc ON mlc.line_id = ml.id WHERE mlc.line_id IS NULL`).
   - La operación de completado de costo genera un registro en `audit_log` con `action = 'inventory.cost_completed'`, `old_data = NULL` y `new_data = {"unit_cost": "..."}`.

2. **Endpoint HTTP para Conciliación de Saldos (`POST /api/v1/inventory/reconciliation`)**:
   - Además de la tarea periódica asíncrona, se expone un endpoint seguro bajo RBAC exclusivo para los roles `Dueño` y `Administrativo`.
   - Permite disparar la verificación cruzada de saldos (`stock_balances` vs suma de deltas en `movement_lines`) bajo nivel de aislamiento transaccional `REPEATABLE READ READ ONLY`, generando alertas automáticas ante cualquier discrepancia.

### 3.14 `stock_balances`

Saldo operativo por variante y sede. Es la fila que se bloquea.

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `variant_id` | `uuid` | FK `variants(id)`, PK compuesta |
| `warehouse_id` | `uuid` | FK `warehouses(id)`, PK compuesta |
| `quantity` | `integer` | `NOT NULL DEFAULT 0` — piezas |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- PK `(variant_id, warehouse_id)`: define el orden de bloqueo (variante, luego sede).
- Índice `(warehouse_id)` para listado por sede.
- `quantity` puede ser negativa solo si `warehouses.allow_negative_stock = true`; lo valida el caso de uso.
- No se guarda pie tablar ni m³.
- La fila se crea con el primer movimiento (`INSERT ... ON CONFLICT DO UPDATE`).

### 3.15 `min_stock`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `variant_id` | `uuid` | FK `variants(id)`, PK compuesta |
| `warehouse_id` | `uuid` | FK `warehouses(id)`, PK compuesta |
| `min_quantity` | `integer` | `NOT NULL`, `CHECK (min_quantity >= 0)` |
| `created_by` | `uuid` | FK `users(id)` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `updated_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- PK `(variant_id, warehouse_id)`.
- Índice `(warehouse_id)` para reporte de mínimos por sede.
- La evaluación de la alerta ocurre al cambiar stock.

### 3.16 `alerts`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `type` | `text` | `NOT NULL`, `CHECK (type IN ('stock_minimo','stock_negativo','diferencia_transferencia','conciliacion'))` |
| `variant_id` | `uuid` | FK `variants(id)` |
| `warehouse_id` | `uuid` | FK `warehouses(id)` |
| `status` | `text` | `NOT NULL DEFAULT 'abierta'`, `CHECK (status IN ('abierta','resuelta'))` |
| `message` | `text` | `NOT NULL` |
| `details` | `jsonb` | |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `resolved_at` | `timestamptz` | |
| `resolved_by` | `uuid` | FK `users(id)` |

- `CHECK ((status = 'abierta' AND resolved_at IS NULL AND resolved_by IS NULL) OR (status = 'resuelta' AND resolved_at IS NOT NULL))`.
- `CHECK (type NOT IN ('stock_minimo','stock_negativo') OR (variant_id IS NOT NULL AND warehouse_id IS NOT NULL))`.
- Índice único parcial sobre `(type, variant_id, warehouse_id) NULLS NOT DISTINCT WHERE status = 'abierta'` (PostgreSQL 15+). Evita duplicar alertas abiertas.
- Índices `(status, created_at)` y `(warehouse_id, status)`.
- La alerta de `stock_negativo` se resuelve automáticamente cuando el saldo vuelve a `>= 0`; la de diferencia de transferencia se resuelve manualmente; la de conciliación se resuelve cuando el job deja de encontrar la diferencia.

### 3.17 `idempotency_keys`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `user_id` | `uuid` | `NOT NULL`, FK `users(id)` |
| `operation` | `text` | `NOT NULL` |
| `key` | `text` | `NOT NULL` |
| `request_hash` | `text` | `NOT NULL` |
| `response_status` | `integer` | `NOT NULL`, `CHECK (response_status >= 200 AND response_status < 300)` |
| `response_body` | `jsonb` | `NOT NULL` |
| `resource_type` | `text` | |
| `resource_id` | `uuid` | |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `expires_at` | `timestamptz` | `NOT NULL` |

- `UNIQUE (user_id, operation, key)`.
- `CHECK (expires_at > created_at)`.
- Índice `(expires_at)` para limpieza; índice `(resource_type, resource_id)` para trazabilidad.
- Retención 30 días.

### 3.18 `transfers`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `code` | `text` | `NOT NULL`, `UNIQUE` (p. ej. `TR-2026-0001`) |
| `origin_warehouse_id` | `uuid` | `NOT NULL`, FK `warehouses(id)` |
| `destination_warehouse_id` | `uuid` | `NOT NULL`, FK `warehouses(id)` |
| `status` | `text` | `NOT NULL DEFAULT 'despachada'`, `CHECK (status IN ('despachada','recibida','anulada'))` |
| `dispatch_document_id` | `uuid` | `NOT NULL`, FK `movement_documents(id)` |
| `receive_document_id` | `uuid` | FK `movement_documents(id)` |
| `cancel_document_id` | `uuid` | FK `movement_documents(id)` |
| `dispatched_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `received_at` | `timestamptz` | |
| `cancelled_at` | `timestamptz` | |
| `created_by` | `uuid` | `NOT NULL`, FK `users(id)` |
| `received_by` | `uuid` | FK `users(id)` |
| `cancelled_by` | `uuid` | FK `users(id)` |
| `observation` | `text` | |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `CHECK (origin_warehouse_id <> destination_warehouse_id)`.
- `CHECK` de estado:
  - `despachada`: `receive_document_id`, `cancel_document_id`, `received_at`, `cancelled_at`, `received_by`, `cancelled_by` nulos.
  - `recibida`: `received_at`, `receive_document_id`, `received_by` no nulos; `cancel_document_id`, `cancelled_at`, `cancelled_by` nulos.
  - `anulada`: `cancelled_at`, `cancel_document_id`, `cancelled_by` no nulos; `receive_document_id`, `received_at`, `received_by` nulos.
- Crear una transferencia = despacharla en la misma transacción. No hay estado `borrador` en el MVP.
- Toda transición de estado (`despachar`, `recibir`, `anular`) ejecuta `SELECT ... FOR UPDATE` sobre la fila de `transfers` y valida el estado estrictamente dentro de la transacción. Esto serializa operaciones concurrentes (p. ej. recepción y anulación simultáneas), garantizando que solo una triunfe y la otra aborte limpiamente.
- Índices de la sección 2.9.

### 3.19 `transfer_lines`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `transfer_id` | `uuid` | `NOT NULL`, FK `transfers(id)` |
| `line_number` | `integer` | `NOT NULL`, `CHECK (line_number > 0)` |
| `variant_id` | `uuid` | `NOT NULL`, FK `variants(id)` |
| `source_movement_line_id` | `uuid` | FK `movement_lines(id)` — referencia al ingreso de origen para resolución de costo por referencia |
| `unit_cost` | `numeric(14,4)` | `CHECK (unit_cost IS NULL OR unit_cost >= 0)` — snapshot opcional; el costo efectivo se resuelve por referencia de `source_movement_line_id` |
| `quantity_dispatched` | `integer` | `NOT NULL`, `CHECK (quantity_dispatched > 0)` |
| `quantity_received` | `integer` | `NOT NULL DEFAULT 0`, `CHECK (quantity_received >= 0)` |
| `difference_reason` | `text` | `CHECK (difference_reason IN ('faltante','danado'))` |
| `difference_observation` | `text` | |

- `UNIQUE (transfer_id, line_number)`.
- `CHECK (quantity_received <= quantity_dispatched)`.
- `CHECK ((quantity_received = quantity_dispatched AND difference_reason IS NULL AND difference_observation IS NULL) OR (quantity_received < quantity_dispatched AND difference_reason IS NOT NULL))`.
- Índice `(variant_id)`.
- Índice parcial `(source_movement_line_id) WHERE source_movement_line_id IS NOT NULL`.
- No se guarda `difference_quantity`: se deriva como `quantity_dispatched - quantity_received`.
- **Resolución de costo por referencia:** `source_movement_line_id` apunta al último ingreso de la variante en la sede origen. El costo de la transferencia y de la recepción en destino se lee dinámicamente de esa línea original (incluyendo sus ajustes posteriores). Si el ingreso original tenía costo pendiente (`unit_cost IS NULL`), cuando Dueño o Administrativo completa el costo en la sede origen, este queda automáticamente resuelto para la transferencia y la recepción en destino, sin clonar `NULL`s estáticos desconectados ni generar tareas pendientes en la sede destino.
- **Limitación documentada:** si la sede origen no registra ningún ingreso previo ni apertura con costo para esa variante, `source_movement_line_id` queda `NULL` y no hay costo de referencia (se computa como sin costo en reportes; no genera pendiente).
- La API omite estrictamente los costos a roles sin permiso (`ventas`, `encargado`).
- El tránsito se deriva de estas líneas para transferencias `despachada`.

### 3.20 `import_batches`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `uuid` | PK |
| `warehouse_id` | `uuid` | `NOT NULL`, FK `warehouses(id)` |
| `status` | `text` | `NOT NULL DEFAULT 'validando'`, `CHECK (status IN ('validando','vista_previa','confirmado','fallido','cancelado'))` |
| `file_name` | `text` | `NOT NULL` |
| `file_hash` | `text` | `NOT NULL` (SHA-256) |
| `business_date` | `date` | `NOT NULL` — fecha de Lima para la apertura |
| `movement_document_id` | `uuid` | FK `movement_documents(id)` |
| `created_by` | `uuid` | `NOT NULL`, FK `users(id)` |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `confirmed_at` | `timestamptz` | |
| `confirmed_by` | `uuid` | FK `users(id)` |

- `CHECK ((status = 'confirmado' AND confirmed_at IS NOT NULL AND confirmed_by IS NOT NULL AND movement_document_id IS NOT NULL) OR (status <> 'confirmado'))`.
- Índice único parcial `(warehouse_id, file_hash) WHERE status = 'confirmado'` para evitar importar dos veces el mismo archivo.
- Una variante no puede tener más de una línea de apertura en la misma sede. La confirmación se rechaza completa con `opening_already_exists` si alguna línea ya fue abierta; no hay reimportación con reemplazo. Se corrige con un ajuste o un ingreso. La verificación se serializa bloqueando la fila de `warehouses`.
- Índice `(warehouse_id, created_at)`.
- No se guardan contadores (`total_rows`, `valid_rows`, `error_rows`): se derivan de `import_batch_rows`.

### 3.21 `import_batch_rows`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `bigserial` | PK |
| `batch_id` | `uuid` | `NOT NULL`, FK `import_batches(id) ON DELETE CASCADE` |
| `row_number` | `integer` | `NOT NULL`, `CHECK (row_number > 0)` |
| `raw_data` | `jsonb` | `NOT NULL` |
| `status` | `text` | `NOT NULL`, `CHECK (status IN ('valida','error','importada'))` |
| `error_message` | `text` | |
| `variant_id` | `uuid` | FK `variants(id)` |
| `quantity` | `integer` | `CHECK (quantity IS NULL OR quantity > 0)` |

- `UNIQUE (batch_id, row_number)`.
- `CHECK ((status = 'error' AND error_message IS NOT NULL) OR (status <> 'error' AND error_message IS NULL))`.
- `CHECK (status <> 'importada' OR (variant_id IS NOT NULL AND quantity IS NOT NULL))`.
- Índice `(batch_id, status)`.

### 3.22 `audit_log`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `bigserial` | PK |
| `occurred_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `actor_user_id` | `uuid` | FK `users(id)` |
| `action` | `text` | `NOT NULL` |
| `entity_type` | `text` | `NOT NULL` |
| `entity_id` | `uuid` | |
| `warehouse_id` | `uuid` | FK `warehouses(id)` |
| `before_data` | `jsonb` | |
| `after_data` | `jsonb` | |
| `ip` | `inet` | |
| `user_agent` | `text` | |
| `request_id` | `text` | |
| `metadata` | `jsonb` | |

- Append-only. El rol de la aplicación tiene `INSERT` y `SELECT`, no `UPDATE`/`DELETE`.
- Se escribe en la **misma transacción** del caso de uso.
- Acciones de costo: `movement_line.cost_completed` (antes `unit_cost = null`, después el valor) y `movement_line.cost_adjusted` (antes/después del ajuste). Ambas registran actor, fecha y `request_id`.
- Índices de la sección 2.10.
- `entity_id` es polimórfico; no lleva FK.

### 3.23 `outbox`

| Columna | Tipo | Restricciones |
| --- | --- | --- |
| `id` | `bigserial` | PK |
| `event_type` | `text` | `NOT NULL` |
| `aggregate_type` | `text` | `NOT NULL` |
| `aggregate_id` | `uuid` | `NOT NULL` |
| `payload` | `jsonb` | `NOT NULL` |
| `status` | `text` | `NOT NULL DEFAULT 'pendiente'`, `CHECK (status IN ('pendiente','procesando','procesado','fallido'))` |
| `attempts` | `integer` | `NOT NULL DEFAULT 0`, `CHECK (attempts >= 0)` |
| `available_at` | `timestamptz` | `NOT NULL DEFAULT now()` |
| `processed_at` | `timestamptz` | |
| `last_error` | `text` | |
| `created_at` | `timestamptz` | `NOT NULL DEFAULT now()` |

- `CHECK ((status = 'procesado' AND processed_at IS NOT NULL) OR (status <> 'procesado' AND processed_at IS NULL))`.
- Índice parcial `(status, available_at) WHERE status IN ('pendiente','fallido')`.
- Índice `(aggregate_type, aggregate_id)`.
- Se escribe en la **misma transacción** del caso de uso.
- Las alertas in-app se escriben directo en `alerts`; `outbox` es para canales externos (WhatsApp futuro).

---

## 4. Flujo transaccional de un cambio de stock

Todo caso de uso de `inventory` sigue este orden:

1. Abrir transacción.
2. Autenticar y autorizar: rol, permiso y sede. Verificar `user_warehouses` (el dueño omite la restricción).
3. Tomar el advisory lock de la clave de idempotencia, leer la fila y, si existe, devolver la respuesta guardada; si no existe, continuar.
4. Validar variantes activas, motivo y observaciones requeridas.
5. Calcular la fecha de negocio en `America/Lima` y convertirla a UTC.
6. Bloquear `stock_balances` con `SELECT … FOR UPDATE` en orden `(variant_id, warehouse_id)`.
7. Calcular el saldo resultante por línea.
8. Si el saldo quedaría negativo y la sede no lo permite, abortar con `422`.
9. Insertar `movement_documents` y `movement_lines`.
10. Actualizar `stock_balances` (`INSERT … ON CONFLICT DO UPDATE`).
11. Marcar `is_below_zero` y exigir observación cuando corresponda.
12. Evaluar `min_stock` y `stock_negativo`: abrir o resolver `alerts`; encolar eventos externos en `outbox`.
13. Insertar `audit_log` de la operación.
14. Insertar `idempotency_keys` con la respuesta serializada.
15. Commit.

Si cualquier paso falla, se revierte todo: no hay movimiento, saldo, alerta, auditoría ni clave de idempotencia parcial.

---

## 5. Vistas y consultas derivadas

Estas consultas no se materializan:

- **Stock por sede:** `stock_balances` unido a `variants` y `warehouses`.
- **Consolidado:** suma de `stock_balances` por variante.
- **Kardex:** `movement_lines` unido a `movement_documents`, ordenado por `movement_date, created_at`.
- **Tránsito:** `transfer_lines` de transferencias `despachada`.
- **Por regularizar:** `stock_balances WHERE quantity < 0`; se cierra con cualquier movimiento que deje el saldo en `>= 0`, incluido un ajuste a cero.
- **Precio actual:** `variant_prices WHERE valid_to IS NULL`.
- **Contadores de importación:** `COUNT(*)` sobre `import_batch_rows` agrupado por `status`.
- **Diferencias de transferencia:** `quantity_dispatched - quantity_received`.
- **Conciliación:** comparación entre `stock_balances` y la suma de efectos de `movement_lines`.

Ninguna de estas consultas se guarda como columna.

---

## 6. Mapa de decisiones de negocio a tablas

| Decisión de la sección 1 | Dónde vive |
| --- | --- |
| Medidas nominales y conversión al guardar | `attribute_definitions.canonical_unit`, `variants.attributes` |
| Pie tablar y m³ derivados | Dominio; no hay columnas |
| Precisión con `numeric` | `numeric` en precios/costos; strings decimales en atributos |
| Precio por variante y sede con historial | `variant_prices.price` + `product_types.price_unit` |
| Unidad de precio por tipo (pie tablar, plancha, …) | `product_types.price_unit` |
| Costo en líneas de entrada y costo heredado en transferencias | `movement_lines.unit_cost`, `transfer_lines.unit_cost` |
| Costo pendiente en ingreso de Encargado | Derivado de `movement_lines.unit_cost IS NULL`; no hay columna `cost_pending` |
| Corrección de costo ya registrado | `movement_line_cost_adjustments` append-only; `movement_lines.unit_cost` no se edita |
| Lote no es unidad de stock | Sin tabla de lotes; `movement_documents.supplier` y costo |
| Retazos y corte | `movement_documents.type = 'corte'`, `cut_id`, `parent_line_id` |
| Merma de corte con motivo | `movement_documents.waste_reason_id`, `waste_observation`; cantidad derivada |
| Movimientos inmutables | `movement_documents`/`movement_lines` sin `UPDATE`/`DELETE`; `type = 'inverso'`; `unit_cost` solo se completa una vez desde `NULL` |
| Motivos de salida configurables | `movement_reasons` |
| Venta con referencia libre | `movement_documents.reference` |
| Transferencias y diferencias | `transfers`, `transfer_lines` |
| Ajustes sin aprobación | `movement_documents.type = 'ajuste'`, `source_type = 'manual'` |
| Stock negativo configurable | `warehouses.allow_negative_stock`, `movement_lines.is_below_zero`, `alerts` |
| Carga inicial por sede | `import_batches`, `movement_documents.type = 'apertura'`; una apertura por variante y sede, sin reemplazo |
| Alertas de stock mínimo | `min_stock`, `alerts` |
| Roles y sedes | `roles`, `users`, `user_warehouses`, `warehouses` |
| Fotos y offline | Sin tablas |

---

## 7. Supuestos y decisiones abiertas

1. **Un rol por usuario** en el MVP. Si se requieren varios, se agrega `user_roles`.
2. **Crear transferencia = despachar** en la misma transacción; no hay estado `borrador`.
3. **Unidad de precio por tipo:** `product_types.price_unit` (tablón = `pie_tablar`, triplay = `plancha`, extensible a otros tipos). El precio se guarda tal como se captura, sin conversión.
4. **Costo de ingreso en la misma `price_unit` del tipo**, con la cantidad en la unidad base de stock. El costo por pieza se deriva. Dueño y Administrativo lo capturan obligatoriamente; el Encargado no lo recibe ni lo envía y la línea queda pendiente. El costo pendiente se completa una sola vez desde `NULL`; las correcciones posteriores van a `movement_line_cost_adjustments`. La recepción de transferencia hereda el costo de referencia del despacho (`transfer_lines.unit_cost`); no es costo promedio.
5. **Constante 423.776 única:** definida una sola vez en el dominio. `m³ = pie tablar ÷ 423.776` (volumen) y `precio por m³ = precio por pie tablar × 423.776` (precio). Cada dirección tiene una prueba unitaria.
6. **Sin precios con fecha futura** en el MVP.
7. **Volumen:** <5 000 variantes por sede y <500 movimientos por día.
8. **PostgreSQL 15+** para `NULLS NOT DISTINCT`; se fija `postgres:16` en Compose y testcontainers.
9. **`btree_gist`** se crea por migración (`CREATE EXTENSION IF NOT EXISTS btree_gist;`) para la restricción de exclusión de precios; la imagen `postgres:16` de Compose y la de `testcontainers-go` incluyen el módulo contrib.
10. **Cambios de atributos en tipos con variantes existentes** requieren un plan controlado (fuera del MVP). La clave canónica es estable porque se construye solo con los atributos presentes.
11. **Política de desactivación:** no se desactivan sedes o variantes con stock distinto de cero sin regularizar; se valida en el caso de uso.

---

## 8. Criterios de aceptación de este documento

- Todas las tablas requeridas por la Fase 0 están especificadas.
- No hay columnas de pie tablar, m³, diferencia de transferencia ni contadores derivados.
- El stock en tránsito no crea una sede ficticia ni una tabla de saldo paralela.
- La lista “por regularizar” se cierra con cualquier movimiento que deje el saldo en `>= 0`, incluido un ajuste a cero, sin conciliación línea por línea con el ingreso.
- La constante 423.776 se define una sola vez; el volumen usa `÷` y el precio usa `×`, con una prueba unitaria por dirección.
- `btree_gist` se crea por migración y está disponible en la imagen `postgres:16` que fijan Compose y `testcontainers-go`; PostgreSQL 15+ es el mínimo por `NULLS NOT DISTINCT`.
- La idempotencia toma el advisory lock antes de leer la clave; dos peticiones concurrentes producen un solo movimiento y la segunda recibe la respuesta guardada.
- `unit_cost` es obligatorio en ingreso de Dueño/Administrativo y en apertura; el Encargado no lo recibe ni lo envía en ingreso y la línea queda con costo pendiente derivado de `NULL`. Es opcional en ajuste y corte, y la recepción de transferencia lo hereda del despacho.
- El costo pendiente se completa una sola vez desde `NULL` con auditoría; una corrección posterior se registra en `movement_line_cost_adjustments` sin editar `movement_lines.unit_cost`.
- El corte compara volumen (tablón) o área (triplay); la merma se registra con motivo y no bloquea; no hay tolerancia.
- La apertura se bloquea por variante y sede; no se reimporta con reemplazo.
- La clave canónica es determinista y única por tipo de producto.
- Las entidades de negocio se desactivan, nunca se borran.
- La unidad de precio es propia de cada tipo (`price_unit`) y el precio/costo se guardan sin conversión.
- El precio actual se obtiene con una sola consulta.
- La idempotencia tiene alcance, tabla y retención definidos.
- Corte, anulación e inverso quedan vinculados al documento original.
- Compras, ventas, devoluciones y aprobación de ajustes se agregan sin migrar datos existentes.
- Cada tabla tiene claves, `CHECK` e índices justificados.

---

**Entregable complementario:** `02-erd.mmd` (Mermaid `erDiagram`), que refleja exactamente este modelo.
