# 03 — Estrategia de inventario

Documento de diseño de la Fase 0. No contiene código de aplicación; define las reglas que la implementación debe cumplir. Se apoya en `PLAN_FASES.md`, `01-analisis-y-arquitectura.md` y `02-modelo-dominio.md`.

## Principios que gobiernan este documento

1. **Un solo escritor de stock:** el módulo `inventory`. `transfers`, `imports` y `catalog` le solicitan movimientos; no escriben `stock_balances`.
2. **Todo cambio de stock es transaccional:** documento, líneas, saldo, alertas, auditoría y outbox se confirman o se revierten juntos.
3. **Los movimientos son estrictamente inmutables en cantidad, sede, variante y motivo:** se corrigen con un movimiento inverso, nunca con `UPDATE` ni `DELETE`. `movement_lines` es de inserción pura (cero updates); el costo unitario de ingreso se desacopla a la tabla append-only `movement_line_costs` (una sola vez por línea), y las correcciones posteriores se registran como ajustes de costo auditados en `movement_line_cost_adjustments`.
4. **Los valores derivados no se persisten:** pie tablar, m³, diferencias de transferencia y contadores se calculan en el dominio o en consultas.
5. **El saldo es el estado:** la lista “por regularizar” se deriva de `stock_balances.quantity < 0`; no hay una tabla de déficits.
6. **La unidad de precio es del tipo de producto:** el precio y el costo se guardan en `product_types.price_unit`, sin conversión.
7. **La constante 423.776 se define una sola vez:** volumen usa `÷`; precio por m³ usa `×`.

---

## 1. Unidades y conversiones

### 1.1 Unidad base de stock

| Concepto | Unidad | Regla |
| --- | --- | --- |
| Stock | Pieza entera | Tablón: 1 pieza. Triplay: 1 plancha. Nunca fracciones. |
| Cantidad de movimiento | Entero positivo | `movement_lines.quantity > 0`; la dirección (`entrada`/`salida`) da el signo. |
| Saldo | Entero | Puede ser negativo solo si la sede lo permite. |

Una plancha cortada no se fracciona en el saldo: se registra como un **corte** (sale la plancha original, entran las piezas resultantes como variantes) o como un ajuste si el negocio lo prefiere. El stock siempre es entero.

### 1.2 Unidad de precio por perfil

| Perfil de medida | `measure_profile` | `price_unit` por defecto | Precio/costo se guarda en |
| --- | --- | --- | --- |
| Tablón | `pie_tablar` | `pie_tablar` | Soles por pie tablar |
| Triplay | `plancha` | `plancha` | Soles por plancha |
| Tipo futuro (listón, etc.) | El que declare | El que declare | La unidad declarada |

- `product_types.price_unit` es la unidad de captura y persistencia del precio y del costo.
- `variant_prices.price` se guarda tal como se captura, sin convertir.
- `movement_lines.unit_cost` se guarda en la misma `price_unit` del tipo; la cantidad de la línea sigue en unidad base de stock.
- La **unidad de venta** (pie tablar, m³, plancha, m²) se elige por operación y no altera el valor persistido.
- `price_unit` es inmutable una vez que el tipo tiene variantes o precios.

### 1.3 Unidades de entrada de medidas

Las medidas se capturan en la unidad que el usuario elija, pero se **normalizan antes de guardar** según `attribute_definitions.canonical_unit`.

| Medida | Unidad canónica | Conversiones aceptadas |
| --- | --- | --- |
| Espesor de tablón | Pulgada (`in`) | mm ÷ 25.4; cm ÷ 2.54; m × 39.3701 |
| Ancho de tablón | Pulgada (`in`) | mm ÷ 25.4; cm ÷ 2.54; m × 39.3701 |
| Largo de tablón | Pie (`ft`) | in ÷ 12; mm ÷ 304.8; cm ÷ 30.48; m ÷ 0.3048 |
| Espesor de triplay | Milímetro (`mm`) | in × 25.4; cm × 10; m × 1000 |
| Largo y ancho de triplay | Según definición (`mm` o `ft`) | La conversión correspondiente |

Factores exactos:

- `1 in = 25.4 mm`
- `1 ft = 12 in = 304.8 mm = 0.3048 m`

En Go, las medidas se manipulan con `math/big.Rat` (racionales exactos) y se persisten con `pgtype.Numeric`; **nunca** con `float64`. La base usa `numeric` para precios y costos.

### 1.4 Fórmulas y constante única

```text
pie tablar = espesor(in) × ancho(in) × largo(ft) ÷ 12
m³         = pie tablar ÷ 423.776
precio/m³  = precio/pie tablar × 423.776
```

La constante `423.776` se define **una sola vez** en el dominio (`boardFootToCubicMeter`). No se duplica el literal en handlers, consultas ni frontend. Las dos direcciones se prueban por separado:

- **Volumen:** `m³ = pt ÷ 423.776`.
- **Precio:** `precio/m³ = precio/pt × 423.776`.

### 1.5 Redondeo

| Contexto | Regla |
| --- | --- |
| Cálculo interno | Sin redondeo. Se usan racionales o `numeric` con precisión suficiente. |
| Persistencia de dinero/costo | `numeric(14,4)`; el valor capturado no se redondea a 2 decimales. |
| Presentación de dinero y cotización | 2 decimales. |
| Presentación de pie tablar | 2 decimales. |
| Presentación de m³ | Hasta 4 decimales como referencia; no se usa el valor mostrado en cálculos. |
| Stock | Entero; no se redondea. |

El redondeo de presentación **nunca** se reutiliza para calcular otro valor. Si la UI muestra `13.33 pt`, el m³ se calcula con `13.333333…`, no con `13.33`.

### 1.6 Ejemplo numérico: tablón 2" × 8" × 10 pies

Medidas nominales:

- Espesor: `2 in`
- Ancho: `8 in`
- Largo: `10 ft`

Cálculos exactos:

```text
pie tablar = 2 × 8 × 10 ÷ 12 = 160 ÷ 12 = 13.333333… pt
m³         = 13.333333… ÷ 423.776 = 0.0314631629… m³
```

Precio de venta supuesto: `S/ 5.00` por pie tablar.

```text
precio por pieza = 5.00 × 13.333333… = S/ 66.666666…  → se muestra S/ 66.67
precio por m³    = 5.00 × 423.776      = S/ 2,118.88   → se muestra S/ 2,118.88
```

Si la venta se cotiza por m³:

```text
0.0314631629… m³ × S/ 2,118.88/m³ = S/ 66.666666… → S/ 66.67
```

El resultado coincide con el precio por pieza; la diferencia es solo de presentación. El costo de ingreso funciona igual: si el costo es `S/ 4.50/pt`, el costo por pieza es `S/ 60.00` y el costo por m³ es `S/ 1,906.99`, pero **se persiste** `S/ 4.50` en `unit_cost`, no los valores derivados.

### 1.7 Ejemplo numérico: plancha de triplay

Medidas supuestas:

- Espesor: `18 mm` = `0.018 m`
- Largo: `2.44 m`
- Ancho: `1.22 m`

```text
área = 2.44 × 1.22 = 2.9768 m²
volumen = 0.018 × 2.9768 = 0.0535824 m³
```

Precio de venta supuesto: `S/ 120.00` por plancha (`price_unit = 'plancha'`).

```text
precio por m² = 120.00 ÷ 2.9768 = S/ 40.311744… → se muestra S/ 40.31
precio por m³ = 120.00 ÷ 0.0535824 = S/ 2,239.5413… → se muestra S/ 2,239.54
```

En el MVP, el precio del triplay **se guarda por plancha**. Los precios por m² o m³ son unidades de venta derivadas para cotizar; no se persisten y no modifican `variant_prices.price`. Si el negocio decide vender triplay por m², la operación elige esa unidad de venta y calcula el importe con el área derivada.

### 1.8 Pruebas unitarias de la constante y las conversiones

| Prueba | Entrada | Resultado esperado |
| --- | --- | --- |
| `TestBoardFoot` | 2 × 8 × 10 | `13.333333… pt` |
| `TestBoardFootToCubicMeter` | `13.333333… pt ÷ 423.776` | `0.0314631629… m³` |
| `TestPricePerCubicMeter` | `S/ 5.00/pt × 423.776` | `S/ 2,118.88/m³` |
| `TestVolumeRoundTrip` | `m³ × 423.776` | Vuelve al pie tablar original |
| `TestPriceRoundTrip` | `precio/m³ ÷ 423.776` | Vuelve al precio por pie tablar |
| `TestTriplayAreaVolume` | 18 mm × 1.22 m × 2.44 m | `2.9768 m²`, `0.0535824 m³` |
| `TestMeasureConversion` | 50.8 mm, 203.2 mm, 3.048 m | `2 in`, `8 in`, `10 ft` |
| `TestDisplayRounding` | `13.333333…` | Muestra `13.33`, pero el cálculo interno conserva el valor exacto |

Las pruebas usan tolerancia de `1e-12` para racionales y comparan `numeric` con escala explícita. No se usa igualdad de `float64`.

---

## 2. Flujo de un movimiento paso a paso

### 2.1 Orden general

```text
Handler HTTP
  → autenticación y autorización
  → validación de formato y de dominio
  → abrir transacción
      → idempotencia
      → bloqueos en orden determinista
      → efectos sobre saldos
      → documento y líneas
      → alertas
      → auditoría
      → outbox
  → commit
  → respuesta
```

La autenticación, la autorización y la validación de dominio ocurren **antes** de abrir la transacción: si fallan, no se escribe nada. La idempotencia, los bloqueos, los efectos, la auditoría y el outbox ocurren **dentro de la misma transacción**. No se hacen llamadas externas (WhatsApp, correo, HTTP) dentro de la transacción; solo se escribe `outbox`.

### 2.2 Paso 0: request y validación de formato

El handler:

1. Decodifica JSON con límite de tamaño.
2. Valida campos obligatorios, tipos, UUIDs, fechas y cantidades con `go-playground/validator`.
3. Rechaza líneas vacías, cantidades no enteras, costos negativos y fechas futuras.
4. No aplica reglas de negocio; eso es del caso de uso.

### 2.3 Paso 1: permisos y alcance por sede

La matriz de permisos de `PLAN_FASES.md` es la fuente. La verificación se hace en el **caso de uso**, no solo en el middleware.

| Operación | Dueño | Administrativo | Ventas | Encargado |
| --- | --- | --- | --- | --- |
| Ingreso | Todas | Sedes asignadas | No | Su sede |
| Salida | Todas | Sedes asignadas | Su sede | Su sede |
| Salida sin stock (cuando saldo < 0) | Todas | Sedes asignadas | Su sede | No |
| Ajuste | Todas | Sedes asignadas | No | Su sede |
| Apertura (importación) | Todas | Sedes asignadas | No | No |
| Corte | Todas | Sedes asignadas | No | Su sede |
| Inverso | Todas | Sedes asignadas | No | Su sede |
| Transferencia: despachar | Todas | Sedes asignadas | No | Como origen |
| Transferencia: recibir | Todas | Sedes asignadas | Su sede | Su sede |
| Transferencia: anular | Todas | Sedes asignadas | No | Como origen |
| Completar costos pendientes | Todas | Sedes asignadas | No | No |
| Ajustar costos ya completados | Todas | Sedes asignadas | No | No |

La apertura no se captura manualmente: se genera al confirmar una importación (dueño o administrativo).

Reglas de alcance y permisos específicos:

- El dueño ve y opera todas las sedes.
- Administrativo, ventas y encargado solo las sedes de `user_warehouses`.
- Ventas solo puede registrar salidas y recepciones en su sede.
- **Salida sin stock (`salida_sin_stock`):** cuando una salida deja el saldo en negativo en sedes con `allow_negative_stock = true`, se exige el permiso `salida_sin_stock` además de la observación obligatoria. Lo poseen Dueño, Administrativo y Ventas. El **Encargado de almacén NO posee este permiso**; si una salida del Encargado dejara saldo negativo, se rechaza con `403 negative_stock_forbidden` ("Tu rol no tiene permiso para registrar salidas que dejen el stock en negativo. Solicita a Ventas o a un Administrador registrar esta salida.").
- Para despachar una transferencia, el usuario debe tener alcance sobre la sede origen; para recibirla, sobre la sede destino.
- Los roles sin permiso de costos (**Ventas y Encargado**) no reciben costos históricos: la API omite `unit_cost` en movimientos, kardex, stock y recepciones de transferencia.
- En el ingreso, la obligatoriedad de `unit_cost` para Dueño y Administrativo se encuentra como **PENDIENTE DE DECISIÓN DEL DUEÑO** (en evaluación si debe ser estrictamente obligatorio o si se permite opcional con pase a bandeja de pendientes). En la implementación técnica actual de la Entrega 4B se admite el envío opcional para facilitar la carga diferida, sujeto a confirmación final del dueño. Para el Encargado de Almacén la regla es taxativa: está **terminantemente prohibido** enviar `unit_cost`; cualquier intento provoca el **rechazo total** de la solicitud con `422 unit_cost_not_allowed`. En el registro físico habitual del Encargado se omite y la línea queda como costo pendiente (evaluado mediante anti-join con `movement_line_costs`).
- **Qué NO genera costo pendiente en ingresos (decisión ratificada en Entrega 4B):** ajustes (costo opcional), cortes (costo opcional), apertura (costo opcional, completable en vista aparte *"Apertura sin costo"*) y recepciones de transferencia (resuelto por referencia). Asimismo, los ingresos revertidos (`reversal_of_id IS NOT NULL`) y los documentos de anulación quedan expresamente excluidos de la bandeja de pendientes para evitar distorsiones contables. Ninguna de estas operaciones genera líneas en la bandeja de ingresos pendientes.
- Dueño y Administrativo tienen la lista de costos pendientes y completan el costo una sola vez en `movement_line_costs`, con el permiso `completar_costos`. La operación respeta el **alcance por sede**: el Administrativo solo puede listar y completar costos de sus sedes asignadas (`user_warehouses`); el Dueño opera todas. Un intento sobre otra sede devuelve `403 cost_completion_forbidden` o `403 warehouse_out_of_scope`. La operación se audita con usuario, fecha, `old_data = NULL` y `new_data = {"unit_cost": "..."}`.
- Una vez completado, el costo no se edita en el lugar. Cualquier intento de completar nuevamente devuelve `409 cost_already_completed`. Las correcciones posteriores se registran como ajuste de costo append-only en `movement_line_cost_adjustments`, con el permiso `ajustar_costos`.
- **Costo en transferencias por referencia:** la recepción de transferencia no clona un costo estático desconectado ni crea un `NULL` huérfano. `transfer_lines` y la línea de recepción referencian el ingreso original de la sede origen (`source_movement_line_id` y `source_entry_line_id`). El costo se resuelve dinámicamente por referencia. Si el ingreso original en origen estaba pendiente, completar el costo en el ingreso original lo resuelve de inmediato en toda la cadena (origen, tránsito y recepción). Si en la sede origen no existía ingreso previo con costo, queda sin costo de referencia (`NULL` sin generar pendiente).
- **Apertura y restricción temporal `ErrCostOnlyForIngress`:** La restricción actual que limita el costeo únicamente a documentos de ingreso es temporal para las Fases 4 y 5. En la Fase 6 (Importación/Migración de saldos iniciales), los saldos de apertura histórica contarán con la vista y flujo dedicado *"Apertura sin costo"* (`/inventario/aperturas-sin-costo`) para permitir su valorización inicial. En ajustes y cortes `unit_cost` sigue siendo opcional.

Si el alcance falla: `403 warehouse_out_of_scope` o `403 forbidden`.

### 2.4 Paso 2: validación de dominio

| Regla | Error |
| --- | --- |
| El documento tiene al menos una línea (salvo la recepción con todas las cantidades en 0) | `validation_error` |
| Una variante no se repite en el mismo documento | `duplicate_variant_in_document` |
| `quantity` entero > 0 | `validation_error` |
| Salida manual y ajuste requieren motivo | `reason_required` |
| Ajuste requiere observación | `observation_required` |
| Salida con flag on que dejaría saldo < 0: exige permiso `salida_sin_stock` y observación obligatoria | `negative_stock_forbidden` / `observation_required` |
| `unit_cost` en líneas de entrada, `>= 0`; para Dueño/Administrativo está PENDIENTE DE DECISIÓN DEL DUEÑO (en 4B es opcional); opcional en apertura, ajuste y corte; en ingreso de Encargado se prohíbe (rechazo total con `422 unit_cost_not_allowed`) y en su flujo normal se omite; la recepción de transferencia se resuelve por referencia | `validation_error` / `unit_cost_not_allowed` |
| Completar costo: línea de ingreso o apertura con `unit_cost IS NULL`; una sola vez; rol con `completar_costos` en sede asignada | `cost_already_completed` / `cost_completion_forbidden` / `warehouse_out_of_scope` / `cost_not_completable` |
| Ajuste de costo: línea de entrada con costo ya registrado; motivo y observación; nuevo costo `>= 0` y distinto del actual | `cost_not_completable` / `cost_adjustment_forbidden` / `validation_error` |
| La variante y la sede están activas | `not_found` o `validation_error` |
| La fecha del movimiento no es futura en Lima | `future_movement_date` |
| Ninguna línea de apertura duplica una variante ya abierta en la sede; si existe, se rechaza el batch completo | `opening_already_exists` |
| La transferencia está en el estado correcto | `invalid_transition` / `cannot_cancel_received_transfer` |
| El documento original no tiene inverso previo | `already_reversed` |
| El original no es un inverso | `cannot_reverse_inverse` |
| El original no es un documento de transferencia (para el inverso general) | `invalid_transition` |
| El inverso requiere motivo y observación | `reason_required` / `observation_required` |
| La suma del volumen (tablón) o área (triplay) de las entradas no supera la de la salida; si la supera, se rechaza | `cut_volume_exceeded` |
| Si la suma de entradas es menor, la diferencia se registra como merma con motivo; no bloquea | `reason_required` |

La validación de stock (suficiente o negativo permitido) se hace **después** del bloqueo, porque depende del saldo actual.

### 2.5 Paso 3: idempotencia

- Header obligatorio `Idempotency-Key` (UUID v4) en operaciones críticas.
- Alcance: `(user_id, operation, key)`.
- `operation`: `movement.ingreso`, `movement.salida`, `movement.ajuste`, `movement.apertura`, `movement.corte`, `movement.inverso`, `transfer.despachar`, `transfer.recibir`, `transfer.anular`, `import.confirmar`.
- `request_hash`: SHA-256 del cuerpo canónico (claves ordenadas, números como strings, sin espacios).
- **Regla de colisión y reintentos:**
  - Si la petición llega con la misma clave y el **mismo** `request_hash`: devuelve la respuesta guardada sin reejecutar (200/201).
  - Si la petición llega con la misma clave pero **distinto** `request_hash` (el usuario modificó el formulario tras un error o intentó reutilizar la clave): el backend **NO** devuelve la respuesta anterior; aborta de inmediato con `409 idempotency_key_reused`.
  - El frontend genera una nueva clave al abrir el formulario, la conserva intacta en reintentos por falla de red, la renueva automáticamente tras éxito y **genera una nueva clave si el usuario modifica cualquier dato del formulario**.
- Al inicio de la transacción, antes de los bloqueos de saldo, se toma un lock de asesoría por la clave. Esto serializa los requests con la misma clave sin necesidad de insertar una fila incompleta:

```sql
SELECT pg_advisory_xact_lock(
    hashtextextended($1 || ':' || $2 || ':' || $3, 0)
);
```

  `$1 = user_id`, `$2 = operation`, `$3 = key`. El lock se libera al hacer commit o rollback.
- Con el lock tomado, se lee la clave existente:

```sql
SELECT request_hash, response_status, response_body
FROM idempotency_keys
WHERE user_id = $1 AND operation = $2 AND key = $3;
```

  - Si existe y el `request_hash` coincide → replay: se devuelve `response_status` (ej. `201 Created` para mutaciones) y `response_body`, con la cabecera unificada `X-Idempotent-Replay: true`. No se ejecuta nada más.
  - Si existe y el `request_hash` es distinto → `409 idempotency_key_reused`.
  - Si no existe, se ejecuta la operación.
- Antes del commit, se inserta la fila con la respuesta ya calculada:

```sql
INSERT INTO idempotency_keys
    (user_id, operation, key, request_hash, response_status, response_body, resource_type, resource_id, expires_at)
VALUES
    ($1, $2, $3, $4, $5, $6, $7, $8, now() + interval '30 days');
```

- Si el `INSERT` viola la unicidad (por una colisión del hash del lock o un bug), se revierte la transacción, se lee la fila existente y se hace replay o se devuelve 409. El lock de asesoría impide que dos transacciones con la misma clave inserten a la vez, así que la fila existente ya está completa.
- Si la transacción falla antes del `INSERT`, no queda fila de idempotencia; el reintento puede ejecutar.
- Retención: 30 días. Un job diario elimina `expires_at < now()`.
- Dos requests concurrentes con la misma clave: el lock de asesoría hace esperar al segundo; cuando el primero confirma, el segundo lee la fila completa y hace replay. Si el primero falla, el segundo ejecuta.

### 2.6 Paso 4: bloqueo ordenado

**Regla:** primero se bloquean **todas** las filas de saldo, en orden determinista; después se aplican todos los efectos. No se intercala bloqueo con actualización.

Antes de este orden se toma el lock de asesoría de idempotencia (sección 2.5).

Orden global:

1. Fila de `transfers` (si la operación es una transferencia).
2. Fila del documento original en `movement_documents` (si es inverso o anulación).
3. Filas de `stock_balances`, ordenadas por `variant_id` y luego `warehouse_id`.
4. Filas de `alerts` (al final, después de los saldos).

El orden de los UUID es el **orden binario de 16 bytes**, no el orden alfabético del texto. En SQL, `ORDER BY variant_id, warehouse_id` usa ese orden; en Go se compara el arreglo de bytes.

Para cada par `(variant_id, warehouse_id)`:

```sql
INSERT INTO stock_balances (variant_id, warehouse_id, quantity, updated_at)
VALUES ($1, $2, 0, now())
ON CONFLICT (variant_id, warehouse_id) DO NOTHING;

SELECT quantity
FROM stock_balances
WHERE variant_id = $1 AND warehouse_id = $2
FOR UPDATE;
```

El `INSERT ... ON CONFLICT DO NOTHING` crea la fila si no existe y no bloquea la existente; el `SELECT ... FOR UPDATE` posterior es el punto de serialización. Dos transacciones que crean la misma fila: una inserta, la otra no; ambas hacen `SELECT ... FOR UPDATE` y la segunda espera a la primera.

**Ejemplo con varias líneas.** Supongamos que en orden binario `V1 < V2 < V3` y `Paita < Talara`. El request trae:

| Línea | Variante | Sede | Dirección | Cantidad |
| --- | --- | --- | --- | --- |
| L1 | V3 | Paita | entrada | 5 |
| L2 | V1 | Talara | salida | 2 |
| L3 | V2 | Paita | entrada | 10 |
| L4 | V1 | Paita | salida | 1 |

El orden de bloqueo es:

```text
1. (V1, Paita)   ← L4
2. (V1, Talara)  ← L2
3. (V2, Paita)   ← L3
4. (V3, Paita)   ← L1
```

Las líneas se actualizan después, en el orden que convenga (por ejemplo, el orden del request). Lo importante es que **todos los locks se toman antes de la primera actualización**.

### 2.6.1 Consolidación de líneas y decisión sobre delta neto cero

Al procesar un documento con múltiples líneas, el caso de uso y el dominio ejecutan la función `ConsolidateLines` previo a cualquier interacción con la base de datos:

1. **Agrupación y suma algebraica:** Agrupa las líneas correspondientes a la misma partición física `(variant_id, warehouse_id)` sumando algebraicamente sus `quantity_delta`.
2. **Rechazo de delta neto cero (`ErrZeroConsolidatedDelta`):** Si la suma neta consolidada para cualquier par `(variante, sede)` resulta exactamente en cero (por ejemplo, si un documento incluye líneas de +10 y -10 que se anulan entre sí para la misma variante y sede), el dominio rechaza la operación inmediatamente con `ErrZeroConsolidatedDelta` (`validation_error`).
   - **Justificación en Fase 4:** En movimientos unitarios locales (ingreso, salida, ajuste, apertura), registrar líneas compensatorias que culminan en un delta cero carece de sentido operativo. Procesarlas bloquearía inútilmente la fila de `stock_balances` (`SELECT ... FOR UPDATE`), saturaría la concurrencia y sembraría líneas en el kardex sin efecto real sobre el inventario.
   - **Revisión en Fase 5 (Transferencias y Cortes):** En la Fase 5 se introducen movimientos entre sedes y transformaciones físicas. Dado que la consolidación particiona estrictamente por `(variant_id, warehouse_id)`, las transferencias inter-sede no se ven afectadas: la sede origen consolida a `-X` y la sede destino consolida a `+X` (dos claves físicas distintas). Para los cortes dentro de la misma sede (donde una plancha/variante original sale con `-1` y varias piezas/variantes resultantes ingresan con `+k`), cada variante tiene su propio `variant_id` y por ende ninguna consolida a cero. En la Fase 5 se revisará si algún proceso de reclasificación o conversión intra-variante excepcional justifica flexibilizar esta regla.
3. **Orden canónico anti-deadlock:** Retorna las claves `StockKey` ordenadas lexicográficamente por sus bytes binarios (`bytes.Compare(v1[:], v2[:])`), garantizando un orden idéntico al `ORDER BY variant_id ASC, warehouse_id ASC` de PostgreSQL.

### 2.6.2 Validación de observación de salida sin stock bajo lock

Validar la observación obligatoria de salida sin stock antes de adquirir los locks deterministas (`FOR UPDATE`) sobre las variantes afectadas introduciría una condición de carrera crítica (race condition) en entornos concurrentes.

**Escenario de contención concurrente:**
Si dos salidas simultáneas de 10 unidades sobre una variante con saldo disponible 15 se procesaran validando la observación previamente fuera de la transacción o antes del lock:
1. Ambas transacciones leerían concurrentemente el saldo desactualizado (15 > 10) y asumirían de forma desincronizada que ninguna de las dos requiere observación.
2. Al serializarse secuencialmente en el commit, la primera consumiría 10 unidades (dejando saldo 5).
3. La segunda transacción aplicaría sus 10 unidades, profundizando el saldo a -5 (en descubierto) en una sede con `allow_negative_stock = true`, pero **sin haber exigido ni registrado la observación obligatoria**, violando la regla de negocio y de auditoría.

**Garantía arquitectónica bajo lock:**
Por lo tanto, la comprobación de si una salida deja el saldo en negativo (`IsUnstockedExit`) y la consiguiente exigencia de la observación se evalúan estrictamente dentro de la transacción, una vez adquirido el lock `FOR UPDATE` en orden canónico determinista sobre el `current_stock` real de la base de datos. Si el saldo consolidado resultante cae en negativo y la petición carece de observación, el caso de uso aborta inmediatamente con `ROLLBACK`, asegurando atomicidad estricta y evitando cualquier inconsistencia transaccional.


Casos especiales:

- **Transferencia:** se bloquean las filas de origen y destino de cada variante, ordenadas por variante y sede. La dirección no altera el orden. Si Paita < Talara, una transferencia Paita → Talara y otra Talara → Paita bloquean primero Paita; no hay deadlock.
- **Corte:** se bloquean la salida y todas las entradas, ordenadas por variante y sede.
- **Inverso general:** se bloquea el documento original (`SELECT ... FOR UPDATE`) y luego los saldos.
- **Anulación de transferencia:** se bloquea la fila de `transfers`, luego el documento de despacho original y luego los saldos de origen.
- **Apertura:** se bloquea la fila de `warehouses` (`SELECT ... FOR UPDATE`) para serializar la verificación de apertura por variante y sede, y luego los saldos.

### 2.7 Paso 5: efectos sobre saldos

Para cada línea:

```text
entrada: stock_balances.quantity = stock_balances.quantity + quantity
salida:  stock_balances.quantity = stock_balances.quantity - quantity
```

Reglas:

- Si la sede **no** permite stock negativo y el resultado de una salida es `< 0`, se rechaza toda la transacción con `insufficient_stock`. No hay efectos parciales.
- Si la sede **sí** permite stock negativo, la salida se aplica; la línea se marca `is_below_zero = true` y exige observación.
- Un ajuste se captura como **cantidad final contada**. El dominio calcula `delta = final - actual`:
  - `delta > 0` → línea de entrada por `delta`.
  - `delta < 0` → línea de salida por `abs(delta)`.
  - `delta = 0` → no se crea movimiento; se informa “sin diferencias”.
- El saldo final del ajuste se escribe como `quantity = final` (bajo lock), no como una suma acumulativa. La línea registra el delta con su dirección.

### 2.8 Paso 6: documento, líneas y vínculos

- Se inserta `movement_documents` con `type`, `warehouse_id`, `movement_date`, `created_by`, `observation`, `source_type`/`source_id`, y los vínculos de corte o inverso.
- Se insertan `movement_lines` con `line_number`, `variant_id`, `direction`, `quantity`, `unit_cost` (solo líneas de entrada), `reason_id`, `observation`, `is_below_zero`, `parent_line_id`/`reversal_of_line_id`.
- `movement_date` es el inicio del día de negocio en `America/Lima`, persistido en UTC. `created_at` es el instante real del servidor.
- `source_type`/`source_id`:
  - Ingreso/salida/ajuste manual: `source_type = 'manual'`, `source_id = NULL`.
  - Apertura desde importación: `source_type = 'import'`, `source_id = import_batches.id`.
  - Corte: `source_type = 'cut'`, `source_id = cut_id` (el mismo UUID de `cut_id`).
  - Transferencia: `source_type = 'transfer'`, `source_id = transfers.id`.
  - Inverso general: `source_type = 'manual'`, `source_id = NULL`; el vínculo es `reversal_of_document_id`.

### 2.9 Paso 7: alertas

Se evalúan en la misma transacción, después de actualizar los saldos:

- **Stock mínimo:** si el saldo queda `<= min_quantity`, se abre o actualiza una alerta `stock_minimo` por `(variante, sede)`. Si se recupera, se resuelve.
- **Stock negativo:** si la línea quedó `is_below_zero`, se abre o actualiza una alerta `stock_negativo` por `(variante, sede)`. Si el saldo vuelve a `>= 0`, se resuelve.
- **Diferencia de transferencia:** si `quantity_received < quantity_dispatched`, se abre o actualiza una alerta `diferencia_transferencia` por `(variante, sede destino)`; `details` incluye los `transfer_id` afectados. Se resuelve manualmente.
- **Conciliación:** la escribe el job de la sección 6, no el flujo normal.

La unicidad de alertas abiertas se apoya en el índice único parcial sobre `(type, variant_id, warehouse_id) NULLS NOT DISTINCT WHERE status = 'abierta'`. Las alertas de diferencia de transferencia usan la variante y la sede destino; `details` lista los `transfer_id` afectados. Si ya existe, se actualiza `message`/`details` en lugar de duplicar.

### 2.10 Paso 8: auditoría

Se escribe `audit_log` en la misma transacción para:

- Ingresos, salidas, ajustes, aperturas, cortes, inversos y transferencias.
- Cambios de configuración de sede (incluido `allow_negative_stock`).
- Resolución manual de alertas.
- Anulaciones y operaciones con stock negativo.

Cada entrada guarda: usuario, acción, entidad, `entity_id`, sede, `before_data`, `after_data`, IP, `user_agent`, `request_id` y timestamp. Para un documento con varias líneas, una entrada por documento con el antes/después de cada línea en JSONB.

`audit_log` es append-only: el rol de la aplicación solo tiene `INSERT` y `SELECT`.

### 2.11 Paso 9: outbox

Se inserta en `outbox` en la misma transacción. No se entrega nada de forma síncrona.

| Evento | Cuándo |
| --- | --- |
| `movement.created` | Todo documento de movimiento confirmado |
| `stock.below_zero` | Una salida deja saldo negativo |
| `stock.min_reached` | El saldo cruza el mínimo |
| `stock.regularized` | El saldo vuelve a `>= 0` y cierra la lista |
| `transfer.dispatched` | Transferencia despachada |
| `transfer.received` | Transferencia recibida, con o sin diferencia |
| `transfer.cancelled` | Transferencia anulada |
| `alert.created` / `alert.resolved` | Alta o cierre de alerta |
| `reconciliation.mismatch` | El job encuentra una diferencia |

El worker de outbox usa `SELECT ... FOR UPDATE SKIP LOCKED`, marca `procesando`, entrega y marca `procesado`; si falla, incrementa `attempts`, guarda `last_error` y calcula `available_at` con backoff. La entrega es idempotente por `event_type` + `aggregate_id` + `id`.

### 2.12 Paso 10: commit y respuesta

- Si todo salió bien: `COMMIT` y respuesta `201` con `document_id`, `type`, `warehouse_id`, `movement_date`, líneas con `stock_after` y `is_below_zero`, alertas creadas y `request_id`.
- Si algo falló: `ROLLBACK`; no queda documento, saldo, alerta, auditoría ni outbox.
- Si el error es un deadlock (`40P01`) o un fallo de serialización (`40001`), se reintenta la transacción hasta 3 veces con backoff y jitter; si persiste, `503 concurrent_conflict` con `Retry-After: 1`. La clave de idempotencia hace seguro el reintento.
- Timeouts: `lock_timeout = 3s`, `statement_timeout = 10s` por transacción. Un timeout de lock se reporta como `503 concurrent_conflict`.

---

## 3. Operaciones: precondiciones y efectos

### 3.1 Ingreso

**Precondiciones**

- Rol: dueño, administrativo o encargado de la sede.
- Sede activa y en alcance.
- Al menos una línea; variante activa; `quantity > 0`.
- `unit_cost` para Dueño/Administrativo: PENDIENTE DE DECISIÓN DEL DUEÑO (en 4B es opcional; si se envía: `>= 0`, en la `price_unit` del tipo).
- Para Encargado: `unit_cost` ausente. Si el request lo incluye, se rechaza la solicitud en su totalidad con `422 unit_cost_not_allowed`.
- `supplier` opcional (texto).
- Fecha no futura.
- `Idempotency-Key`.

**Efectos**

- `stock_balances.quantity += quantity` por línea.
- Se guarda `unit_cost` en la línea cuando el rol lo captura; no se calcula costo promedio.
- Si el Encargado registra el ingreso, `unit_cost` queda `NULL` y la línea se expone con `cost_pending = true`. El valor no se completa en esta operación.
- Si el saldo estaba negativo y queda `>= 0`, se resuelve la alerta `stock_negativo` y el par sale de “por regularizar”.
- Se evalúa stock mínimo.
- Auditoría y outbox (`movement.created`, posiblemente `stock.regularized`).

### 3.2 Salida

**Precondiciones**

- Rol: dueño, administrativo, ventas o encargado de la sede.
- Sede activa y en alcance.
- Motivo obligatorio (`movement_reasons.kind = 'salida'`).
- Referencia libre opcional (cliente o guía) para venta.
- Si la sede no permite negativo: stock suficiente en **todas** las líneas.
- Si la sede permite negativo: observación obligatoria cuando el saldo quede `< 0`.
- `Idempotency-Key`.

**Efectos**

- `stock_balances.quantity -= quantity` por línea.
- Si el resultado es `< 0`: se rechaza (flag off) o se marca `is_below_zero = true` con observación (flag on).
- Alerta `stock_negativo` si corresponde; alerta `stock_minimo` si cruza el mínimo.
- Auditoría y outbox.

### 3.3 Ajuste

**Precondiciones**

- Rol: dueño, administrativo o encargado de la sede.
- Motivo obligatorio (`kind = 'ajuste'`); observación obligatoria.
- Se captura la cantidad final contada (`quantity_final >= 0`) por variante.
- `unit_cost` opcional, `>= 0`, en la `price_unit` del tipo.
- Si el flag de negativo está off, el ajuste no puede dejar el saldo `< 0`.
- `Idempotency-Key`.

**Efectos**

- `delta = quantity_final - quantity_actual`.
- `delta > 0` → línea de entrada; `delta < 0` → línea de salida; `delta = 0` → sin movimiento.
- El saldo queda exactamente en `quantity_final`.
- Si el ajuste lleva un saldo negativo a `0`, se resuelve la alerta `stock_negativo` y el par sale de “por regularizar”. No se concilia con la salida original.
- Auditoría con antes/después y outbox.

### 3.4 Apertura

**Precondiciones**

- Rol: dueño o administrativo (confirmación de importación).
- En el MVP la apertura solo se crea al confirmar una importación; no hay apertura manual.
- Ninguna línea corresponde a una variante que ya tenga apertura confirmada en esa sede. Si existe, se rechaza el batch completo con `opening_already_exists`; se corrige con un ajuste o un ingreso, no con reimportación.
- Una segunda importación para la misma sede puede abrir variantes nuevas; no puede reabrir una variante ya abierta.
- Líneas con variante y cantidad > 0; `unit_cost` obligatorio en la línea de entrada.
- Fecha de negocio de la apertura (puede ser pasada).
- `Idempotency-Key`; si viene de importación, la confirmación del batch es idempotente.

**Efectos**

- `stock_balances.quantity += quantity` por línea.
- Documento `type = 'apertura'`, `source_type = 'import'`, `source_id = import_batches.id`.
- `import_batches.status = 'confirmado'`, `movement_document_id`, `confirmed_at`, `confirmed_by`.
- Auditoría y outbox.

**Decisión:** se bloquea y se exige ajuste o ingreso, en lugar de permitir una reimportación con reemplazo auditado. Los movimientos son inmutables y un reemplazo duplicaría el conteo o exigiría un inverso más una nueva apertura; para el MVP, el ajuste es más simple y deja rastro claro. Si más adelante se necesita reimportar, se hace con un inverso explícito y una apertura nueva, nunca con reemplazo silencioso.

### 3.5 Corte

**Precondiciones**

- Rol: dueño, administrativo o encargado de la sede.
- Todas las líneas en la misma sede.
- Exactamente **1 línea de salida** (la pieza original) y **N líneas de entrada** (retazos), N ≥ 1.
- La variante original tiene stock suficiente, salvo que el flag de negativo esté on.
- Las variantes de retazo existen o se crean en `catalog` dentro de la misma transacción.
- La suma del volumen derivado de las entradas no supera la de la salida: pie tablar/m³ para tablón y área m² para triplay. Si la supera, `cut_volume_exceeded`.
- Si la suma de entradas es menor, la diferencia se registra como merma con motivo (`waste_reason_id` y `waste_observation`) y **no bloquea** la operación.
- Para triplay, la comparación es por área (m²), no por volumen: el corte mantiene el espesor.
- Sin tolerancia: cualquier ganancia de volumen/área (entradas > salida) se rechaza; la pérdida se registra exacta. No se configura un porcentaje de tolerancia en el MVP.
- `unit_cost` opcional, `>= 0`, en la `price_unit` del tipo.
- `cut_id` único; `parent_line_id` en cada entrada apunta a la salida.
- `Idempotency-Key`.

**Efectos**

- Salida: `stock_balances.quantity -= 1` de la variante original.
- Entradas: `stock_balances.quantity += quantity` de cada retazo.
- Documento `type = 'corte'`, `cut_id`, líneas con `parent_line_id`.
- Si hay merma, el documento guarda `waste_reason_id` y `waste_observation`; la cantidad de merma se deriva de las líneas y no se persiste.
- Si la salida deja el saldo negativo, se aplica la regla de stock negativo.
- Auditoría y outbox.

### 3.6 Movimiento inverso

**Precondiciones**

- Rol: dueño, administrativo o encargado de la sede.
- El documento original existe, está en la misma sede y no es de tipo `inverso`.
- El original no tiene ya un inverso (`already_reversed`).
- El original no es un documento de transferencia; para transferencias se usa el flujo de anulación o un ajuste.
- Las líneas del inverso coinciden con las del original: misma variante, misma cantidad, dirección opuesta.
- Motivo/observación obligatorios.
- `Idempotency-Key`.

**Efectos**

- Se crea un documento `type = 'inverso'`, `reversal_of_document_id = original.id`, `source_type = 'manual'`, `source_id = NULL`.
- Cada línea inversa referencia `reversal_of_line_id` y aplica el efecto opuesto.
- Si el inverso deja un saldo negativo y el flag está off, se rechaza; si está on, se marca y se alerta.
- Si el inverso cierra un saldo negativo, se resuelve la alerta y sale de “por regularizar”.
- Auditoría y outbox.

### 3.7 Transferencia: despacho

**Precondiciones**

- Rol: dueño, administrativo o encargado de la sede origen.
- Origen y destino distintos; ambos activos; el usuario tiene alcance sobre el origen.
- Al menos una línea; variante activa; cantidad > 0.
- Stock suficiente en origen, salvo flag de negativo on.
- `transfer_lines.unit_cost` se copia del último costo de ingreso de la variante en la sede origen (costo de referencia); si no hay, queda `NULL`. No es costo promedio ni capa de costo.
- `Idempotency-Key`.

**Efectos**

- Documento `type = 'transferencia_despacho'` en origen, `source_type = 'transfer'`, `source_id = transfers.id`, líneas de salida.
- `transfers.status = 'despachada'`, `dispatch_document_id`, `dispatched_at`, `created_by`.
- Se guarda `transfer_lines.unit_cost`; la línea de salida del despacho no lleva `unit_cost`.
- El despachador con permiso de costos puede verlo; sin permiso, la API lo omite.
- El origen descuenta; el destino **no** cambia.
- El tránsito se deriva de `transfer_lines` de transferencias `despachada`.
- Si el origen queda negativo, se marca y se alerta.
- Auditoría y outbox (`transfer.dispatched`).

### 3.8 Transferencia: recepción

**Precondiciones**

- Rol: dueño, administrativo, ventas o encargado de la sede destino.
- La transferencia está `despachada`; si está `recibida` o `anulada`, `invalid_transition`.
- El usuario tiene alcance sobre el destino.
- Por línea: `0 <= quantity_received <= quantity_dispatched`.
- Si `quantity_received < quantity_dispatched`, `difference_reason` obligatorio (`faltante` o `danado`) y observación.
- El receptor nunca digita `unit_cost`: se copia de `transfer_lines.unit_cost`. Si el rol no tiene permiso de costos, la API no lo devuelve.
- `Idempotency-Key`.

**Efectos**

- Documento `type = 'transferencia_recepcion'` en destino, `source_type = 'transfer'`, `source_id = transfers.id`, líneas de entrada solo por las cantidades recibidas > 0.
- Las líneas de entrada usan `unit_cost = transfer_lines.unit_cost` cuando existe.
- `transfer_lines.quantity_received`, `difference_reason`, `difference_observation` se actualizan.
- `transfers.status = 'recibida'`, `receive_document_id`, `received_at`, `received_by`.
- El destino suma lo recibido; la diferencia no se suma a ningún saldo (es una pérdida real).
- Si hay diferencia, se abre o actualiza la alerta `diferencia_transferencia` y se emite `transfer.received`.
- Si todas las líneas se reciben con 0, el documento de recepción no tiene líneas de movimiento; la transferencia queda `recibida` con todas las diferencias registradas.
- Si luego aparecen las unidades faltantes, se registran como ingreso o ajuste en destino; la transferencia no se reabre.

### 3.9 Transferencia: anulación

**Precondiciones**

- Rol: dueño, administrativo o encargado de la sede origen.
- `transfers.status = 'despachada'`; si está `recibida`, `cannot_cancel_received_transfer`; si está `anulada`, `invalid_transition`.
- El usuario tiene alcance sobre el origen.
- Motivo y observación obligatorios.
- `Idempotency-Key`.

**Efectos**

- Documento `type = 'inverso'` en origen, `reversal_of_document_id = transfers.dispatch_document_id`, `source_type = 'transfer'`, `source_id = transfers.id`, líneas de entrada por las cantidades despachadas.
- `transfers.status = 'anulada'`, `cancel_document_id`, `cancelled_at`, `cancelled_by`.
- El origen recupera el stock; el destino no cambia.
- Si el origen estaba negativo por el despacho, la anulación puede cerrar la lista “por regularizar”.
- Auditoría y outbox (`transfer.cancelled`).

### 3.10 Resumen de estados de transferencia y concurrencia

| Estado | Quién | Efecto | Transiciones |
| --- | --- | --- | --- |
| `despachada` | Origen | Origen descontó; tránsito derivado | → `recibida`, → `anulada` |
| `recibida` | Destino | Destino sumó lo recibido; diferencia registrada | Terminal |
| `anulada` | Origen | Inverso devuelve el stock al origen | Terminal |

No hay estado `borrador`. Crear una transferencia = despacharla en la misma transacción. Una transferencia `recibida` no se anula; se corrige con ajuste.

#### Concurrencia crítica: Recepción y Anulación simultáneas
Tanto `ReceiveTransferUseCase` como `CancelTransferUseCase` ejecutan como primer paso dentro de su transacción:
```sql
SELECT status, destination_warehouse_id, origin_warehouse_id FROM transfers
WHERE id = $1 FOR UPDATE;
```
Esto serializa de forma determinista ambas operaciones sobre la misma fila:
1. **Si la recepción toma el lock primero:** valida `status = 'despachada'`, suma stock en destino, pasa el estado a `recibida` y hace `COMMIT`. La transacción de anulación, que esperaba en el lock, despierta, lee la fila actualizada con `status = 'recibida'` y aborta inmediatamente con `409 cannot_cancel_received_transfer` ("Una transferencia recibida no se puede anular. Corrige con un ajuste.").
2. **Si la anulación toma el lock primero:** valida `status = 'despachada'`, inserta el movimiento inverso en origen, pasa el estado a `anulada` y hace `COMMIT`. La transacción de recepción despierta, lee `status = 'anulada'` y aborta con `409 invalid_transition` ("La transferencia no está en el estado necesario para esta acción.").
3. **Prueba obligatoria:** `TestTransfer_ConcurrentReceiveAndCancel` en `tests/integration/transfers/` lanza dos goroutines concurrentes sobre la misma transferencia en estado `despachada`; comprueba que exactamente una tiene éxito (200 OK) y la otra recibe el error 409 correspondiente, sin saldos corruptos ni estados inconsistentes.

### 3.11 Completar costo de línea de ingreso o apertura

**Ruta:** `POST /api/v1/inventory/movement-lines/{line_id}/cost`.

**Request:** `{ "unit_cost": "12.5000" }` (string decimal, en la `price_unit` del tipo).

**Precondiciones**

- Rol con permiso `completar_costos` (Dueño o Administrativo).
- Alcance sobre la sede del documento: el Administrativo solo puede operar sobre sedes asignadas en `user_warehouses`; si la sede del documento no le pertenece, se rechaza con `403 warehouse_out_of_scope`. El Dueño opera todas las sedes.
- La línea existe, es de entrada y pertenece a un documento `document_type IN ('ingreso', 'apertura')` sin `source_entry_line_id`.
- `unit_cost IS NULL`; si ya tiene costo, `cost_already_completed`.
- Líneas de corte, ajuste o recepción de transferencias: devuelven `cost_not_completable`.
- **Vistas en frontend:** las líneas de `ingreso` con costo nulo se listan en `/inventario/costos-pendientes`; las líneas de `apertura` con costo nulo se listan en la vista separada `/inventario/aperturas-sin-costo`. Ambos flujos consumen este mismo endpoint backend de completado único.
- `unit_cost >= 0`; si no, `validation_error`.
- La línea no es de apertura, ajuste, corte ni recepción de transferencia; en esos casos, `cost_not_completable`.
- No requiere `Idempotency-Key`: la condición `unit_cost IS NULL` y el lock de la línea hacen que dos intentos concurrentes produzcan un solo completado.

**Efectos**

- Se bloquea la línea (`SELECT ... FOR UPDATE`) y se actualiza `unit_cost` solo si sigue en `NULL`.
- Se registra `audit_log` con acción `movement_line.cost_completed`, actor, fecha, `before_data = {unit_cost: null}` y `after_data = {unit_cost}`.
- No cambia stock, no crea movimiento, no emite outbox.
- Respuesta: `line_id`, `unit_cost`, `cost_pending: false`, `completed_at`, `completed_by`.
- Si dos usuarios completan a la vez, el segundo recibe `cost_already_completed` y la UI refresca la línea.

### 3.12 Ajuste de costo ya completado

**Ruta:** `POST /api/v1/inventory/movement-lines/{line_id}/cost-adjustments`.

**Request:** `{ "new_unit_cost": "13.2000", "reason": "Factura corregida", "observation": "Proveedor emitió nota de crédito" }`.

**Precondiciones**

- Rol con permiso `ajustar_costos` (Dueño o Administrativo) y alcance sobre la sede del documento; si no, `cost_adjustment_forbidden`.
- La línea es de entrada y tiene costo registrado (`unit_cost IS NOT NULL` o un ajuste previo). Si sigue pendiente, `cost_not_completable`; primero se completa.
- `new_unit_cost >= 0` y distinto del costo efectivo actual; si no, `validation_error`.
- `reason` y `observation` obligatorios; si faltan, `validation_error`.
- No requiere `Idempotency-Key`: cada ajuste es una fila nueva; el cliente debe evitar dobles envíos en la UI.

**Efectos**

- Se inserta `movement_line_cost_adjustments` con `old_unit_cost` (costo efectivo actual), `new_unit_cost`, motivo, observación, usuario, fecha y `request_id`.
- Se registra `audit_log` con acción `movement_line.cost_adjusted` y antes/después.
- `movement_lines.unit_cost` **no se modifica**; el costo efectivo para reportes es el último ajuste, o el costo original si no hay ajustes.
- No cambia stock, no crea movimiento, no emite outbox.
- Respuesta: `adjustment_id`, `line_id`, `old_unit_cost`, `new_unit_cost`, `created_at`, `created_by`.

---

## 4. Stock negativo controlado

### 4.1 Configuración

- `warehouses.allow_negative_stock` (default `false`).
- Solo dueño puede cambiarlo; el cambio se audita.
- El flag se lee al inicio de la operación. Un cambio concurrente aplica a las operaciones que inicien después de su commit; las operaciones en curso usan el valor leído y el cambio queda auditado.
- Apagar el flag **no** corrige saldos negativos existentes: la lista “por regularizar” sigue hasta que un movimiento deje el saldo en `>= 0`.

### 4.2 Con el flag desactivado

- Cualquier salida que deje el saldo `< 0` se rechaza con `409 insufficient_stock`.
- La validación se hace después del bloqueo y antes de escribir; si una línea falla, se rechaza todo el documento.
- El error incluye `variant_id`, `warehouse_id`, `available`, `requested` y `line_number`.

### 4.3 Con el flag activado

- La salida se permite; la línea se marca `is_below_zero = true`.
- La observación es obligatoria (CHECK de base y validación de dominio).
- La API devuelve `stock_status: "sin_stock"` y `is_below_zero: true`.
- Se abre una alerta `stock_negativo` por `(variante, sede)`; si ya existe una abierta, se actualiza la cantidad y el mensaje.
- Se emite `stock.below_zero` al outbox; el dueño recibe la notificación in-app (WhatsApp en fase 8).
- Varias salidas negativas de la misma variante y sede comparten una sola alerta abierta.

### 4.4 Lista “por regularizar”

Es una consulta, no una tabla:

```sql
SELECT sb.warehouse_id,
       sb.variant_id,
       sb.quantity AS negative_quantity,
       sb.updated_at,
       w.name AS warehouse_name,
       p.name AS product_name,
       v.canonical_key
FROM stock_balances sb
JOIN warehouses w ON w.id = sb.warehouse_id
JOIN variants v ON v.id = sb.variant_id
JOIN products p ON p.id = v.product_id
WHERE sb.quantity < 0
ORDER BY sb.updated_at ASC;
```

La UI muestra variante, sede, cantidad negativa, días en negativo y último movimiento; el kardex conserva la observación de la salida que dejó el faltante y la trazabilidad completa.

### 4.5 Cierre

- Se cierra cuando **cualquier** movimiento deja el saldo en `>= 0`: un ingreso, una entrada de transferencia, un inverso o un ajuste positivo que lo deje exactamente en cero.
- No se concilia el ingreso contra la salida original línea por línea; el saldo es el estado.
- Al cerrarse, se resuelve la alerta `stock_negativo` en la misma transacción y se emite `stock.regularized`.
- Si el saldo pasa de `-5` a `-2`, la alerta sigue abierta con la nueva cantidad; si pasa a `0` o más, se cierra.

### 4.6 Casos borde

- Flag off y saldo actual negativo: una salida que lo haga más negativo se rechaza; un ingreso o ajuste que lo mejore se permite.
- Flag off y ajuste a `0`: se permite porque mejora el saldo y cierra la lista.
- Flag on y ajuste a `0`: se permite; cierra la lista.
- Una transferencia recibida en una sede con saldo negativo lo mejora; si no llega a `0`, la lista sigue.
- Una anulación de transferencia despachada con stock negativo devuelve el stock al origen y puede cerrar la lista.

---

## 5. Concurrencia

### 5.1 Garantías

1. **Sin actualizaciones perdidas:** cada fila de saldo se bloquea con `SELECT ... FOR UPDATE` antes de leer y escribir.
2. **Sin stock negativo no permitido:** la validación se hace con el saldo bloqueado, no con una lectura previa.
3. **Sin deadlocks:** todas las transacciones bloquean en el mismo orden global (idempotencia → transfer/documento original → saldos ordenados por variante y sede → alertas).
4. **Sin duplicados por doble toque:** la clave de idempotencia se reserva con un lock de asesoría y se inserta en la misma transacción.
5. **Sin efectos parciales:** todo el documento se confirma o se revierte.
6. **Alertas consistentes:** se escriben en la misma transacción que el saldo.

### 5.2 Caso 1: dos salidas simultáneas

**Escenario:** variante V1, sede Paita, saldo 10, flag de negativo off. Dos usuarios registran una salida de 7 cada uno al mismo tiempo.

**Sin bloqueo:** ambas leen 10, ambas escriben 3; una venta se pierde y el saldo queda mal.

**Con bloqueo:** la primera transacción bloquea `(V1, Paita)`, valida 10 − 7 = 3, escribe 3 y confirma. La segunda espera; al obtener el lock ve 3, calcula 3 − 7 = −4, y como el flag está off, rechaza con `insufficient_stock`.

**Resultado esperado:** una salida exitosa, una rechazada, saldo final 3, un solo documento, conciliación correcta.

**Variante con flag on:** ambas salidas se permiten; la segunda deja el saldo en −4, marca `is_below_zero`, exige observación y abre una alerta. Saldo final −4; conciliación correcta.

**Prueba:** `TestConcurrentExitsSameBalance` con `testcontainers-go` y `postgres:16`; dos goroutines con barrera; repetir 20 veces con datos frescos; con flag off, exactamente un éxito y un `insufficient_stock`; con flag on, dos éxitos y una línea `is_below_zero`; ejecutar con `-race`; verificar que no haya `40P01`.

### 5.3 Caso 2: transferencias cruzadas Paita ↔ Talara

**Escenario:** V1 con stock 10 en Paita y 10 en Talara. Transferencia A: Paita → Talara, cantidad 5. Transferencia B: Talara → Paita, cantidad 5. Se despachan simultáneamente.

**Sin orden:** A bloquea Paita y espera Talara; B bloquea Talara y espera Paita → deadlock.

**Con orden:** ambas ordenan los pares por `variant_id` y `warehouse_id`. Si Paita < Talara, ambas bloquean primero `(V1, Paita)` y luego `(V1, Talara)`. Una espera a la otra; no hay ciclo. Ambas terminan; saldo final 5 en cada sede.

**Prueba:** `TestConcurrentCrossTransfers` con dos goroutines, barrera, 50 repeticiones; verificar que ambas respondan éxito (con stock suficiente), que no haya `40P01` ni `40001`, y que el saldo final sea 5/5. Agregar un caso con tres variantes para verificar el orden por variante.

### 5.4 Caso 3: corte simultáneo

**Escenario:** V1 (tablón original) con stock 1 en Paita, flag off. Corte A: V1 → V2 (2 retazos). Corte B: V1 → V3 (2 retazos). Ambos al mismo tiempo.

**Con orden:** ambos bloquean `(V1, Paita)` primero; uno gana, descuenta el original y suma su retazo; el otro ve el saldo 0, intenta restar 1 y, con flag off, recibe `insufficient_stock`. No hay efectos parciales: no se crea el retazo del corte rechazado.

**Resultado esperado:** un corte exitoso, uno rechazado, V1 = 0, solo un retazo con stock, conciliación correcta.

**Variante con flag on:** ambos cortes se permiten; V1 = −1; el segundo marca `is_below_zero` y alerta; ambos retazos existen.

**Prueba:** `TestConcurrentCutsSameOriginal`; además `TestConcurrentCutAndSaleRetazo` para verificar que un corte y una salida del retazo se serializan por la fila del retazo sin deadlock.

### 5.5 Caso 4: idempotencia concurrente

**Escenario:** dos requests idénticos con la misma `Idempotency-Key`.

**Resultado esperado:** uno ejecuta y crea el documento; el otro hace replay con el mismo cuerpo, status 201 y `X-Idempotent-Replay: true`; hay un solo documento; la conciliación es correcta.

**Prueba:** `TestConcurrentIdempotentRequests`; dos goroutines con la misma clave y payload; verificar un solo `movement_documents`; mismo `document_id`; mismo estado HTTP; repetir con payload distinto y verificar `409 idempotency_key_reused`.

### 5.6 Caso 5: mismo conjunto de variantes en distinto orden

**Escenario:** dos documentos con las mismas variantes, pero líneas en orden distinto.

**Resultado esperado:** ambos ordenan los locks por variante y sede; no hay deadlock; los saldos finales son la suma de ambos documentos.

**Prueba:** `TestLockOrderIndependentOfLineOrder`; dos goroutines; 50 repeticiones; sin `40P01`; conciliación correcta.

### 5.7 Aislamiento y reintentos

- Nivel de aislamiento: `READ COMMITTED` (default de PostgreSQL) + row locks. No se usa `SERIALIZABLE`; la serialización la da el lock de la fila de saldo.
- Reintentos: solo para `40P01` (deadlock) y `40001` (serialization failure), hasta 3 veces, con backoff y jitter. Con el orden de locks, no deberían ocurrir.
- `lock_timeout = 3s` y `statement_timeout = 10s`; un timeout de lock se reporta como `503 concurrent_conflict`.
- La clave de idempotencia permite reintentar sin duplicar.

### 5.8 Infraestructura de pruebas

- `testcontainers-go` y Compose fijan `postgres:16` (PostgreSQL 15+ es el mínimo por `NULLS NOT DISTINCT`; la imagen incluye `btree_gist`); migraciones con `goose`; `pgxpool`.
- Cada prueba crea su base o esquema y lo limpia con `t.Cleanup`.
- Barrera con `sync.WaitGroup` + canal; recolección de errores por goroutine.
- `go test -race ./...` en CI.
- Aserciones: éxito/error esperado, saldo final, número de documentos, `is_below_zero`, alertas abiertas, conciliación, ausencia de `40P01`/`40001`.

---

## 6. Conciliación: saldo = suma de movimientos

### 6.1 Invariante

Para cada `(variant_id, warehouse_id)`:

```text
stock_balances.quantity =
    Σ (entrada: +quantity, salida: −quantity) de movement_lines
    del mismo warehouse_id y variant_id
```

El tránsito no participa: no está en `stock_balances`. Un saldo negativo es válido si la sede lo permite; la conciliación solo compara saldo contra suma de movimientos, no contra cero.

### 6.2 Consulta de verificación

```sql
WITH movement_effect AS (
    SELECT md.warehouse_id,
           ml.variant_id,
           SUM(CASE ml.direction
                   WHEN 'entrada' THEN ml.quantity
                   ELSE -ml.quantity
               END) AS movement_sum
    FROM movement_documents md
    JOIN movement_lines ml ON ml.document_id = md.id
    GROUP BY md.warehouse_id, ml.variant_id
)
SELECT sb.warehouse_id,
       sb.variant_id,
       sb.quantity AS balance,
       COALESCE(me.movement_sum, 0) AS movement_sum,
       sb.quantity - COALESCE(me.movement_sum, 0) AS difference
FROM stock_balances sb
LEFT JOIN movement_effect me
       ON me.warehouse_id = sb.warehouse_id
      AND me.variant_id = sb.variant_id
WHERE sb.quantity <> COALESCE(me.movement_sum, 0);
```

Se ejecuta como una sola sentencia para ver un snapshot consistente. Si se separa en varios pasos, usar `REPEATABLE READ`.

### 6.3 Job de verificación

| Aspecto | Decisión |
| --- | --- |
| Frecuencia | Diaria a las 02:00 `America/Lima`; además, bajo demanda desde la pantalla del dueño. |
| Alcance | Todas las sedes y variantes con fila en `stock_balances`. |
| Salida | Lista de diferencias; no corrige. |
| Alertas | Crea o actualiza una alerta `conciliacion` por `(variante, sede)` con `details`: saldo, suma de movimientos, diferencia, último movimiento y último documento. |
| Duplicados | Usa el índice único parcial de alertas abiertas; si ya existe, actualiza `message`/`details`. |
| Resolución | Si el par deja de tener diferencia, resuelve la alerta (`status = 'resuelta'`, `resolved_at`, `resolved_by = NULL`). |
| Auditoría | Escribe `audit_log` con acción `reconciliation.mismatch` cuando crea o actualiza una alerta; no en cada corrida sin cambios. |
| Outbox | Emite `reconciliation.mismatch` para el dueño. |
| Errores del job | Se registran con `slog`; el job no tumba la API; se reintenta en la próxima corrida. |
| Permisos | Rol de base con `SELECT` sobre todo e `INSERT`/`UPDATE` en `alerts`, `INSERT` en `audit_log` y `outbox`; sin `UPDATE`/`DELETE` sobre stock o movimientos. |

### 6.4 Qué hace si encuentra diferencias

1. **No corrige automáticamente.** Una corrección automática ocultaría un bug o una edición manual.
2. Registra la alerta con el detalle y la auditoría.
3. Notifica al dueño in-app (y por WhatsApp en fase 8).
4. El dueño investiga el kardex y el último documento.
5. La corrección se hace con un **ajuste** explícito, con motivo y observación; queda auditada.
6. Si la diferencia se debe a un bug, se corrige el bug y luego se ajusta; el job resolverá la alerta cuando el saldo coincida.

### 6.5 Casos especiales

- **Saldo negativo permitido:** no es una diferencia; la suma de movimientos también es negativa y la igualdad se cumple.
- **Saldo negativo en sede con flag off:** es una violación de integridad. El job crea una alerta `conciliacion` con el detalle “saldo negativo en sede que no lo permite”; no la trata como stock negativo normal.
- **Fila de saldo sin movimientos y cantidad 0:** no es diferencia.
- **Fila de saldo sin movimientos y cantidad distinta de 0:** es diferencia; se alerta.
- **Transferencia en tránsito:** no participa; el origen ya descontó y el destino aún no sumó. La conciliación por sede sigue siendo válida.

### 6.6 Pruebas

| Prueba | Acción | Resultado |
| --- | --- | --- |
| `TestReconciliationNoDifferences` | Movimientos normales | Job no crea alertas |
| `TestReconciliationDetectsMismatch` | Alterar `stock_balances` directamente en la prueba | Job crea alerta `conciliacion`, no corrige |
| `TestReconciliationIdempotent` | Correr el job dos veces con la misma diferencia | Una sola alerta abierta; se actualiza |
| `TestReconciliationResolves` | Ajustar el saldo para que coincida y correr el job | Alerta resuelta |
| `TestReconciliationNegativeAllowed` | Saldo negativo con flag on | No es diferencia |
| `TestReconciliationNegativeNotAllowed` | Saldo negativo con flag off | Alerta de integridad |

---

## 7. Errores de dominio y reporte al usuario

### 7.1 Formato uniforme

```json
{
  "error": {
    "code": "insufficient_stock",
    "message": "No hay stock suficiente de Tablón 2 x 8 x 10 en Paita. Disponible: 3; solicitado: 7.",
    "details": [
      {
        "field": "lines[0].quantity",
        "issue": "insufficient_stock",
        "variant_id": "…",
        "warehouse_id": "…",
        "available": 3,
        "requested": 7
      }
    ],
    "request_id": "req_01J…"
  }
}
```

- El frontend decide por `code`, no por el texto.
- `message` está en español y es apto para mostrar al usuario.
- `details` permite resaltar el campo y mostrar números.
- `request_id` sirve para soporte y logs.

### 7.2 Catálogo de errores

| Código | HTTP | Mensaje al usuario | Cuándo |
| --- | --- | --- | --- |
| `validation_error` | 400 | “Los datos del movimiento no son válidos. Revisa los campos marcados.” | Formato, campos obligatorios, cantidades no enteras. |
| `unauthenticated` | 401 | “Tu sesión expiró. Vuelve a iniciar sesión.” | Token ausente o vencido. |
| `forbidden` | 403 | “No tienes permiso para realizar esta operación.” | Rol sin permiso. |
| `warehouse_out_of_scope` | 403 | “No tienes acceso a la sede seleccionada.” | Sede fuera de `user_warehouses`. |
| `negative_stock_forbidden` | 403 | “Tu rol no tiene permiso para registrar salidas que dejen el stock en negativo. Solicita a Ventas o a un Administrador registrar esta salida.” | Rol Encargado intenta registrar salida que deja saldo < 0. |
| `not_found` | 404 | “No encontramos la variante, la sede o el documento solicitado.” | Entidad inexistente o inactiva. |
| `insufficient_stock` | 409 | “No hay stock suficiente de {producto} en {sede}. Disponible: {disponible}; solicitado: {solicitado}.” | Salida con flag off que dejaría saldo negativo. |
| `reason_required` | 422 | “Selecciona un motivo para la salida, el ajuste o la merma.” | Falta `reason_id` o el motivo de merma del corte. |
| `observation_required` | 422 | “Debes registrar una observación cuando la salida deja el stock en negativo, cuando registras un ajuste o cuando la merma lo exige.” | Falta observación obligatoria. |
| `duplicate_variant_in_document` | 422 | “Una variante no puede repetirse en el mismo movimiento. Agrupa las cantidades en una sola línea.” | Variante repetida. |
| `future_movement_date` | 422 | “La fecha del movimiento no puede ser futura.” | Fecha > hoy en Lima. |
| `cut_volume_exceeded` | 422 | “Los retazos superan el volumen o área de la pieza original. Revisa las medidas.” | Suma de entradas > salida (volumen o área). |
| `opening_already_exists` | 409 | “Esta variante ya tiene una apertura en esta sede. Usa un ajuste o un ingreso; no se reimporta.” | Apertura duplicada por variante y sede. |
| `unit_cost_not_allowed` | 422 | “Tu rol no registra el costo en el ingreso. El costo quedará pendiente para que lo complete un administrador.” | Encargado (o rol sin permiso) envía `unit_cost` en un ingreso. |
| `cost_completion_forbidden` | 403 | “No tienes permiso para completar costos.” | Rol sin `completar_costos` intenta completar un costo. |
| `cost_adjustment_forbidden` | 403 | “No tienes permiso para ajustar costos.” | Rol sin `ajustar_costos` intenta corregir un costo completado. |
| `cost_already_completed` | 409 | “Esta línea ya tiene un costo registrado. Si necesitas corregirlo, usa un ajuste de costo.” | Completar una línea con `unit_cost` no nulo. |
| `cost_not_completable` | 422 | “Esta línea no tiene un costo pendiente que se pueda completar.” | Línea que no es ingreso, que no es de entrada o que sigue pendiente al intentar ajustar. |
| `invalid_transition` | 409 | “La transferencia no está en el estado necesario para esta acción.” | Recibir/anular en estado incorrecto. |
| `cannot_cancel_received_transfer` | 409 | “Una transferencia recibida no se puede anular. Corrige con un ajuste.” | Anulación de `recibida`. |
| `already_reversed` | 409 | “Este movimiento ya tiene un inverso registrado.” | Doble inverso. |
| `cannot_reverse_inverse` | 422 | “Un movimiento inverso no se puede revertir con otro inverso. Crea una corrección nueva.” | Inverso de inverso. |
| `idempotency_key_reused` | 409 | “La clave de idempotencia ya se usó con otros datos. Recarga la operación.” | Misma clave, distinto payload. |
| `concurrent_conflict` | 503 | “No pudimos completar la operación por un cambio simultáneo. Intenta nuevamente.” | Deadlock, serialización o timeout de lock. |
| `internal_error` | 500 | “Ocurrió un error inesperado. Intenta nuevamente o contacta al administrador. Código: {request_id}.” | Fallo no controlado. |

### 7.3 Replay de idempotencia

No es un error. Se devuelve el mismo estado (201 Created para mutaciones) y cuerpo guardados, con la cabecera unificada `X-Idempotent-Replay: true`. La UI puede mostrar “Operación ya registrada” en lugar de un error y refrescar el documento.

### 7.4 Cómo se reporta en el frontend

- **Interceptor HTTP:** lee `error.code`, muestra un toast con `error.message` y adjunta `request_id` en el detalle.
- **Formularios:** los `details[].field` se mapean a los controles; se marca el campo y se muestra el `issue` traducido.
- **Stock insuficiente:** modal con producto, sede, disponible y solicitado; botón “Ver stock” y “Corregir cantidad”.
- **Permisos:** mensaje claro; no se muestran datos de la sede no autorizada.
- **Conflicto de estado:** mensaje y botón “Actualizar” para recargar la transferencia.
- **Concurrencia:** mensaje con botón “Reintentar”; se reutiliza la misma `Idempotency-Key`.
- **Error interno:** mensaje genérico con `request_id`; no se muestran stack traces, SQL ni detalles internos.
- **Ventas y Encargado:** no se muestran costos históricos. En ingreso, el Encargado no ve ni envía `unit_cost`; la línea muestra `cost_pending`. Dueño y Administrativo ven la lista de costos pendientes y la acción “Completar costo”.
- **Costo ya completado:** `cost_already_completed` refresca la línea; la UI ofrece “Ajustar costo” si el rol tiene `ajustar_costos`.
- **Costo no completable:** `cost_not_completable` explica que la línea no es un ingreso pendiente y no ofrece la acción.
- **Costo enviado por Encargado:** `unit_cost_not_allowed` se muestra como error de formulario; el campo no existe en la UI del Encargado.

### 7.5 Logging

- Errores de dominio: `slog.Warn` con `code`, `request_id`, `user_id`, `warehouse_id` y `document_id` si existe. No son errores del servidor.
- Errores internos: `slog.Error` con `request_id` y stack trace en el log, nunca en la respuesta.
- No se registran contraseñas, tokens, secretos ni costos en logs accesibles a roles sin permiso de costos.

### 7.6 Pruebas de errores

- Pruebas de tabla por cada código: entrada inválida → HTTP, `code`, `message`, `details`.
- Pruebas de API con `httptest`: verificar el formato uniforme y que `request_id` esté presente.
- Prueba de que Ventas y Encargado no reciben `unit_cost` en consultas de stock/kardex ni en recepciones; el Encargado tampoco lo envía en ingreso y la línea queda con `cost_pending = true`.
- Prueba de que Dueño/Administrativo completan un costo una sola vez desde `NULL`, que el segundo intento devuelve `cost_already_completed` y que la auditoría guarda antes/después.
- Prueba de que un ajuste de costo inserta una fila append-only, no modifica `movement_lines.unit_cost`, no cambia stock y queda auditado.
- Prueba de que un Encargado que envía `unit_cost` recibe `unit_cost_not_allowed` y no se crea el ingreso.
- Prueba de replay: misma clave y payload → mismo cuerpo, status 201 y `X-Idempotent-Replay: true`; misma clave y distinto payload → 409.
- Prueba de que un error de dominio no deja documentos, saldos, alertas, auditoría ni outbox.

---

## 8. Criterios de aceptación de este documento

- Las unidades, conversiones y ejemplos numéricos del tablón y del triplay son correctos y no usan `float`.
- La constante 423.776 se define una sola vez; volumen usa `÷` y precio usa `×`, con prueba por dirección.
- El flujo de movimiento describe validación, permisos, alcance, idempotencia, bloqueo ordenado, saldo, auditoría y outbox en una transacción.
- El orden de bloqueo con varias líneas está explicitado y es independiente del orden del request.
- Cada operación (ingreso, salida, ajuste, apertura, corte, inverso y transferencia) tiene precondiciones y efectos sobre saldos.
- El stock negativo controlado incluye flag por sede, marca “sin stock”, observación obligatoria, alerta y cierre automático al volver a `>= 0`, incluido un ajuste a cero.
- Los casos de concurrencia (dos salidas, transferencias cruzadas Paita ↔ Talara, corte simultáneo, idempotencia) tienen prueba concreta con `testcontainers-go`.
- La conciliación saldo = suma de movimientos tiene consulta y job con frecuencia, manejo de diferencias y prohibición de autocorrección.
- Los errores de dominio se reportan con el formato uniforme y mensajes en español.
- La idempotencia toma el advisory lock antes de leer la clave; dos peticiones concurrentes con la misma clave producen un solo movimiento y la segunda recibe la respuesta guardada.
- `unit_cost` en ingreso para Dueño/Administrativo está PENDIENTE DE DECISIÓN DEL DUEÑO (en 4B es opcional); el Encargado no lo recibe ni lo envía en ingreso (si lo envía, rechazo total con `422 unit_cost_not_allowed`) y la línea queda con costo pendiente derivado de `NULL`. Es opcional en ajuste y corte, y en la recepción de transferencia se hereda del despacho.
- El costo pendiente se completa una sola vez desde `NULL` con el permiso `completar_costos`; una corrección posterior se registra como ajuste append-only con `ajustar_costos`, sin editar `movement_lines.unit_cost`.
- El corte compara volumen (tablón) o área (triplay); si las entradas superan la salida se rechaza, y si son menores la diferencia se registra como merma con motivo sin bloquear.
- La apertura se bloquea por variante y sede; no se reimporta con reemplazo, se corrige con ajuste o ingreso.
- PostgreSQL 15+ queda fijado como `postgres:16` en Compose y testcontainers, con `btree_gist`.
- No se introduce código de aplicación ni se persisten valores derivados.
