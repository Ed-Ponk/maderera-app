# 05 — Flujos Detallados de Negocio

Este documento especifica de extremo a extremo los flujos operativos críticos de la Maderera San Judas Tadeo. Cada flujo detalla la experiencia mobile en el celular, la llamada HTTP, la orquestación del caso de uso, la transacción de base de datos con sus bloqueos atómicos, los ejemplos reales de JSON, el manejo de errores y la visibilidad por rol.

---

## 1. Convenciones y Estándares de los Flujos

1. **Orden de Bloqueo Canónico (Anti-Deadlock):** Toda operación que modifica o valida stock bloquea las filas de `stock_balances` mediante `SELECT ... FOR UPDATE` ordenadas de forma determinista: primero por `variant_id ASC` y segundo por `warehouse_id ASC`.
2. **Idempotencia Transaccional:** Operaciones de mutación (`ingreso`, `salida`, `transferencia`, `corte`, `apertura`) aceptan el header `Idempotency-Key: <UUIDv4>`. El backend toma un advisory lock transaccional (`pg_advisory_xact_lock(hashtext('idempotency:' || key))`), garantizando que reintentos o dobles toques no dupliquen movimientos ni saldos.
3. **Confidencialidad de Costos:** Los roles sin permiso `ver_costos_compra` (**Ventas** y **Encargado**) jamás reciben `unit_cost` en las respuestas de la API (`stock`, `kardex`, `transferencias`, `movimientos`). El campo se omite (`omitempty` con valor `nil` en Go) a nivel de DTO de salida. El endpoint de costos pendientes devuelve `403 cost_completion_forbidden` a estos roles.
4. **Búsqueda y Selección Rápida de Variantes (hasta 5 000 variantes por sede):**
   - **1 toque (Frecuentes / Recientes):** el bottom sheet de selección despliega inmediatamente las 5 variantes recientes del usuario y el top 5 de más rotación de la sede activa. Tocar una de ellas la selecciona en **1 solo toque**.
   - **2 toques (Filtros por facetas):** chips horizontales para filtrar por Tipo (cargados dinámicamente desde `product_types`: `Tablón`, `Triplay` en el catálogo inicial) y Medidas (Espesor: `1"`, `2"`; Ancho: `6"`, `8"`; Largo: `10'`, `12'`). Dos toques reducen 5,000 variantes a menos de 10 opciones legibles.
   - **2 a 3 toques (Búsqueda predictiva con debounce):** input con `autofocus` y debounce de 300 ms que busca en memoria sobre catálogo precargado o API rápida. Soporta fragmentos de clave o nombre comercial (p. ej. `"torn 2x8 10"`). La lista filtra instantáneamente (<50 ms en local).
5. **Mobile-First Real:** Pantallas diseñadas para un ancho base de 360 px, operables con una sola mano, objetivos táctiles mínimos de 44 × 44 px, teclado optimizado (`inputmode="numeric"` para piezas enteras, `inputmode="decimal"` para costos y medidas) y retroalimentación inmediata sin saltos de layout.
6. **Cálculos en Dominio:** Medidas en pies tablares y m³ se derivan en tiempo de ejecución:
   $$\text{Pie Tablar (PT)} = \frac{\text{Espesor (pulg)} \times \text{Ancho (pulg)} \times \text{Largo (pies)}}{12}$$
   $$\text{m}^3 = \frac{\text{Pie Tablar}}{423.776}$$

---

## 2. Flujo A: Ingreso de Tablones a Sede Paita

Llegan **20 tablones de Tornillo, 2" × 8" × 10 pies**, a la sede **Paita**.  
- **Cálculo derivado:** Cada pieza tiene $\frac{2 \times 8 \times 10}{12} = 13.3333\text{ PT}$.  
- **Total ingresado:** $20 \times 13.3333 = 266.6667\text{ PT}$.

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuario (Encargado / Admin)
    participant UI as Frontend Angular (Móvil)
    participant API as MovementHandler
    participant UC as RegisterEntryUseCase
    participant DB as PostgreSQL (Tx)

    U->>UI: Abre pantalla "Nuevo Ingreso" y selecciona variante
    alt Rol Encargado
        UI->>UI: Campo "Costo" NO visible
        U->>UI: Digita 20 piezas y confirma
        UI->>API: POST /api/v1/inventory/movements/entry (sin unit_cost)
    else Rol Administrativo / Dueño
        UI->>UI: Campo "Costo" visible y obligatorio
        U->>UI: Digita 20 piezas, costo S/ 8.5000 y confirma
        UI->>API: POST /api/v1/inventory/movements/entry (con unit_cost)
    end
    API->>UC: Execute(cmd)
    UC->>DB: BEGIN TX
    UC->>DB: Advisory Lock (Idempotency Key)
    UC->>DB: SELECT FOR UPDATE stock_balances (Tornillo, Paita)
    UC->>DB: INSERT INTO movement_documents (type='ingreso')
    UC->>DB: INSERT INTO movement_lines (direction='entrada', qty=20, unit_cost=...)
    UC->>DB: UPDATE stock_balances (quantity += 20)
    UC->>DB: INSERT INTO audit_log & outbox
    UC->>DB: COMMIT TX
    DB-->>API: Documento creado
    API-->>UI: 201 Created (Envelope JSON)
    UI-->>U: Muestra resumen (cost_pending=true para Encargado)
```

---

### A.1 Registrado por el Encargado de Almacén (Sin Costo)

El Encargado no tiene acceso a los precios de compra pactados con el proveedor. Su labor es verificar la recepción física.

#### Pasos en el celular (4 toques)
1. **Toque 1:** En la barra inferior, toca **"+ Ingreso"**. La app selecciona por defecto la sede asignada (Paita) y fecha de hoy.
2. **Toque 2:** Toca el buscador **"Buscar madera..."**. Se abre un bottom sheet; escribe "tornillo 2x8" y selecciona la variante `Tornillo 2" x 8" x 10'`.
3. **Toque 3:** En el campo cantidad, digita `20` (o usa el stepper `+`). El campo costo **no existe** en su pantalla.
4. **Toque 4:** Toca el botón fijo inferior **"Registrar Ingreso (20 piezas)"**.
   - **Qué ve el Encargado:** Tarjeta de confirmación con check verde: *"Ingreso registrado: 20 piezas de Tornillo 2" x 8" x 10' (266.67 PT). Costo pendiente de validación administrativa."*

#### Petición HTTP
```http
POST /api/v1/inventory/movements/entry HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_encargado>
Idempotency-Key: a1b2c3d4-e5f6-7a8b-9c0d-1e2f3a4b5c6d
Content-Type: application/json

{
  "warehouse_id": "018f3a2b-1111-7000-8000-000000000001",
  "movement_date": "2026-11-15T10:30:00Z",
  "supplier": "Forestal Marañón S.A.C.",
  "lines": [
    {
      "variant_id": "018f3a2b-4444-7000-8000-000000000010",
      "quantity": 20
    }
  ]
}
```

#### Respuesta HTTP (201 Created)
```json
{
  "data": {
    "id": "018f3a2b-9999-7000-8000-000000000101",
    "warehouse_id": "018f3a2b-1111-7000-8000-000000000001",
    "type": "ingreso",
    "movement_date": "2026-11-15T10:30:00Z",
    "supplier": "Forestal Marañón S.A.C.",
    "lines": [
      {
        "id": "018f3a2b-aaaa-7000-8000-000000000201",
        "line_number": 1,
        "variant_id": "018f3a2b-4444-7000-8000-000000000010",
        "direction": "entrada",
        "quantity": 20,
        "cost_pending": true
      }
    ],
    "created_at": "2026-11-15T10:30:02Z",
    "created_by": "018f3a2b-0000-7000-8000-000000000004"
  }
}
```
*(Nótese que `unit_cost` es omitido en el JSON porque el rol Encargado no tiene permiso para ver costos).*

---

### A.2 Registrado por el Administrativo (Con Costo)

El Administrativo tiene la factura o guía del proveedor con el precio de compra pactado.

#### Pasos en el celular (5 toques)
1. **Toque 1:** Toca **"+ Ingreso"**.
2. **Toque 2:** Selecciona la variante `Tornillo 2" x 8" x 10'`.
3. **Toque 3:** Digita `20` en cantidad.
4. **Toque 4:** En el campo obligatorio **"Costo unitario (S/ por pie tablar)"**, digita `8.50`. El subtotal derivado se calcula en pantalla: $266.6667\text{ PT} \times \text{S/ } 8.50 = \text{S/ } 2,266.67$.
5. **Toque 5:** Toca **"Registrar Ingreso (S/ 2,266.67)"**.
   - **Qué ve el Administrativo:** Confirmación con detalle de piezas, volumen y valorización total.

#### Petición HTTP
```http
POST /api/v1/inventory/movements/entry HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_administrativo>
Idempotency-Key: b2c3d4e5-f6a7-8b9c-0d1e-2f3a4b5c6d7e
Content-Type: application/json

{
  "warehouse_id": "018f3a2b-1111-7000-8000-000000000001",
  "movement_date": "2026-11-15T10:35:00Z",
  "supplier": "Forestal Marañón S.A.C.",
  "lines": [
    {
      "variant_id": "018f3a2b-4444-7000-8000-000000000010",
      "quantity": 20,
      "unit_cost": "8.5000"
    }
  ]
}
```

#### Respuesta HTTP (201 Created)
```json
{
  "data": {
    "id": "018f3a2b-9999-7000-8000-000000000102",
    "warehouse_id": "018f3a2b-1111-7000-8000-000000000001",
    "type": "ingreso",
    "movement_date": "2026-11-15T10:35:00Z",
    "supplier": "Forestal Marañón S.A.C.",
    "lines": [
      {
        "id": "018f3a2b-aaaa-7000-8000-000000000202",
        "line_number": 1,
        "variant_id": "018f3a2b-4444-7000-8000-000000000010",
        "direction": "entrada",
        "quantity": 20,
        "unit_cost": "8.5000",
        "cost_pending": false
      }
    ],
    "created_at": "2026-11-15T10:35:01Z",
    "created_by": "018f3a2b-0000-7000-8000-000000000002"
  }
}
```

---

### A.3 Completado del Costo Pendiente (Dueño / Administrativo)

El ingreso registrado por el Encargado quedó con `cost_pending = true`. El Administrativo de Paita o el Dueño ingresan a regularizar el costo.

#### Pasos en el celular (3 toques)
1. **Toque 1:** Abre el menú y selecciona **"Costos Pendientes"** (muestra un badge con el conteo de pendientes).
2. **Toque 2:** En la tarjeta *"Tornillo 2x8x10' - 20 pzas - Paita (Forestal Marañón)"*, toca **"Completar costo"**.
3. **Toque 3:** En el bottom sheet, ingresa `8.50` y toca **"Guardar Costo"**.
   - **Qué ve el Administrativo:** La tarjeta se desvanece de la lista y se muestra toast: *"Costo registrado exitosamente"*.

#### Petición HTTP
```http
POST /api/v1/inventory/movement-lines/018f3a2b-aaaa-7000-8000-000000000201/cost HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_administrativo>
Content-Type: application/json

{
  "unit_cost": "8.5000"
}
```

#### Transacción de Base de Datos
```sql
BEGIN;
-- 1. Bloqueo de la línea y verificación de alcance
SELECT ml.id, ml.unit_cost, ml.document_type, ml.direction, md.warehouse_id
FROM movement_lines ml
JOIN movement_documents md ON md.id = ml.document_id
WHERE ml.id = '018f3a2b-aaaa-7000-8000-000000000201'
FOR UPDATE;

-- Validaciones de Caso de Uso:
-- - md.warehouse_id en user_warehouses del usuario (o usuario es Dueño). Si no: 403 warehouse_out_of_scope
-- - ml.document_type = 'ingreso' AND ml.direction = 'entrada'. Si no: 422 cost_not_completable
-- - ml.unit_cost IS NULL. Si no: 409 cost_already_completed

-- 2. Actualización atómica única
UPDATE movement_lines
SET unit_cost = 8.5000
WHERE id = '018f3a2b-aaaa-7000-8000-000000000201'
  AND unit_cost IS NULL;

-- 3. Registro en auditoría
INSERT INTO audit_log (actor_user_id, action, entity_type, entity_id, before_data, after_data, occurred_at)
VALUES (
  '018f3a2b-0000-7000-8000-000000000002',
  'movement_line.cost_completed',
  'movement_line',
  '018f3a2b-aaaa-7000-8000-000000000201',
  '{"unit_cost": null}',
  '{"unit_cost": "8.5000"}',
  NOW()
);

COMMIT;
```

#### Respuesta HTTP (200 OK)
```json
{
  "data": {
    "line_id": "018f3a2b-aaaa-7000-8000-000000000201",
    "unit_cost": "8.5000",
    "cost_pending": false,
    "completed_at": "2026-11-15T11:00:00Z",
    "completed_by": "018f3a2b-0000-7000-8000-000000000002"
  }
}
```

#### Errores Posibles en el Flujo A
| Código de Error | HTTP | Mensaje para el Usuario | Causa / Comportamiento UI |
| --- | --- | --- | --- |
| `unit_cost_not_allowed` | 422 | "Tu rol no registra el costo en el ingreso. El costo quedará pendiente para que lo complete un administrador." | Si un Encargado manipula la petición e intenta enviar `unit_cost`. |
| `cost_already_completed` | 409 | "Esta línea ya tiene un costo registrado. Si necesitas corregirlo, usa un ajuste de costo." | Dos administradores intentan completar la misma línea en simultáneo. La UI refresca la lista y retira el ítem. |
| `cost_completion_forbidden` | 403 | "No tienes permiso para completar costos." | Rol Ventas o Encargado intenta llamar al endpoint. |
| `warehouse_out_of_scope` | 403 | "No tienes acceso a la sede seleccionada." | Administrativo intenta completar un costo de una sede no asignada en `user_warehouses`. |
| `duplicate_variant_in_document` | 422 | "Una variante no puede repetirse en el mismo movimiento. Agrupa las cantidades en una sola línea." | Se envían dos líneas con la misma variante en la petición. |

---

## 3. Flujo B: Salida de Triplay por Venta

Se registra la venta de **3 planchas de Triplay Fenólico 18mm 4' × 8'** en la sede **Sullana**.  
Referencia de venta: `"Cliente: Constructora del Norte - Guía 001-4521"`.

```mermaid
sequenceDiagram
    autonumber
    actor V as Vendedor
    participant UI as Frontend Angular
    participant API as MovementHandler
    participant UC as RegisterExitUseCase
    participant DB as PostgreSQL (Tx)

    V->>UI: Registra salida de 3 planchas (Ref: Guía 001-4521)
    UI->>API: POST /api/v1/inventory/movements/exit
    API->>UC: Execute(cmd)
    UC->>DB: BEGIN TX
    UC->>DB: Advisory Lock (Idempotency Key)
    UC->>DB: SELECT quantity FROM stock_balances FOR UPDATE (Triplay, Sullana)
    alt Saldo suficiente (stock >= 3)
        UC->>DB: UPDATE stock_balances (quantity -= 3)
        UC->>DB: INSERT movement_documents & lines
        UC->>DB: COMMIT TX
        API-->>UI: 201 Created (Venta confirmada)
    else Saldo insuficiente y allow_negative_stock = false
        UC->>DB: ROLLBACK TX
        API-->>UI: 409 Conflict (insufficient_stock)
        UI-->>V: Modal de error: "Disponible: 1, Solicitado: 3"
    else Saldo insuficiente y allow_negative_stock = true
        Note over UC,DB: Requiere observación obligatoria
        UC->>DB: UPDATE stock_balances (quantity -= 3, queda en negativo)
        UC->>DB: INSERT movement_lines (is_below_zero=true, observation=...)
        UC->>DB: INSERT alerts (type='negative_stock', status='open')
        UC->>DB: INSERT outbox (event='stock.negative')
        UC->>DB: COMMIT TX
        API-->>UI: 201 Created (Salida autorizada con alerta)
    end
```

---

### B.1 Caso con Stock Suficiente

Hay 10 planchas en saldo; la venta se descuenta normalmente.

#### Pasos en el celular (4 toques)
1. **Toque 1:** Toca **"- Salida"**.
2. **Toque 2:** Selecciona `Triplay Fenólico 18mm 4' x 8'`.
3. **Toque 3:** Digita `3` en cantidad, selecciona motivo `"Venta"` y pega/digita la referencia `"Constructora del Norte - Guía 001-4521"`.
4. **Toque 4:** Toca **"Confirmar Salida (3 planchas)"**.
   - **Qué ve el Vendedor:** Pantalla verde de venta registrada. Saldo restante: 7 planchas.

#### Petición HTTP
```http
POST /api/v1/inventory/movements/exit HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_ventas>
Idempotency-Key: c3d4e5f6-a7b8-9c0d-1e2f-3a4b5c6d7e8f
Content-Type: application/json

{
  "warehouse_id": "018f3a2b-2222-7000-8000-000000000002",
  "movement_date": "2026-11-15T11:15:00Z",
  "reason_id": "018f3a2b-3333-7000-8000-000000000001",
  "reference": "Cliente: Constructora del Norte - Guía 001-4521",
  "lines": [
    {
      "variant_id": "018f3a2b-5555-7000-8000-000000000020",
      "quantity": 3
    }
  ]
}
```

#### Respuesta HTTP (201 Created)
```json
{
  "data": {
    "id": "018f3a2b-9999-7000-8000-000000000103",
    "warehouse_id": "018f3a2b-2222-7000-8000-000000000002",
    "type": "salida",
    "reference": "Cliente: Constructora del Norte - Guía 001-4521",
    "lines": [
      {
        "id": "018f3a2b-aaaa-7000-8000-000000000203",
        "line_number": 1,
        "variant_id": "018f3a2b-5555-7000-8000-000000000020",
        "direction": "salida",
        "quantity": 3,
        "is_below_zero": false
      }
    ],
    "created_at": "2026-11-15T11:15:02Z",
    "created_by": "018f3a2b-0000-7000-8000-000000000003"
  }
}
```

---

### B.2 Stock Insuficiente con Flag Desactivado (`allow_negative_stock = false`)

La sede Sullana solo tiene **1 plancha física** en saldo; se intentan vender 3 planchas.

#### Comportamiento del Sistema
El backend realiza el lock, detecta que $1 - 3 = -2 < 0$, aborta la transacción y devuelve error `409 Conflict`.

#### Respuesta HTTP (409 Conflict)
```json
{
  "error": {
    "code": "insufficient_stock",
    "message": "No hay stock suficiente de Triplay Fenólico 18mm 4' x 8' en Sullana. Disponible: 1; solicitado: 3.",
    "details": [
      {
        "field": "lines[0].quantity",
        "issue": "insufficient_stock",
        "available": 1,
        "requested": 3
      }
    ],
    "request_id": "req-98765-ab-01"
  }
}
```

#### Experiencia Mobile
La pantalla abre un modal centrado con icono ámbar de advertencia:
- **Título:** Stock insuficiente.
- **Detalle:** *"Solo hay 1 plancha disponible en Sullana (solicitaste 3)."*
- **Acciones (2 botones):**
  1. *"Corregir a 1 plancha"* (actualiza automáticamente la cantidad en el formulario a 1).
  2. *"Ver stock en otras sedes"* (abre consulta rápida: Talara tiene 25 planchas, Paita 14).

---

### B.3 Stock Insuficiente con Flag Activado (`allow_negative_stock = true`)

La sede Sullana tiene habilitada la venta sin stock bajo control (Opción A). El cliente necesita llevarse las 3 planchas de inmediato porque el camión con reposición está en camino.

#### Reglas de Negocio y Control de Permisos
1. **Permiso `salida_sin_stock` obligatorio:** únicamente **Dueño**, **Administrativo** y **Ventas** poseen este permiso.
2. **Encargado de almacén restringido:** si un Encargado intenta registrar una salida que dejaría el saldo en negativo, el caso de uso rechaza la operación con `403 negative_stock_forbidden` ("Tu rol no tiene permiso para registrar salidas que dejen el stock en negativo. Solicita a Ventas o a un Administrador registrar esta salida.").
3. **Observación obligatoria:** si el usuario posee el permiso, es **obligatorio** registrar una observación justificativa. La línea queda con `is_below_zero = true`. Se genera una alerta y el movimiento entra a la lista *"por regularizar"*.

#### Petición HTTP
```http
POST /api/v1/inventory/movements/exit HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_ventas>
Idempotency-Key: c3d4e5f6-a7b8-9c0d-1e2f-3a4b5c6d7e90
Content-Type: application/json

{
  "warehouse_id": "018f3a2b-2222-7000-8000-000000000002",
  "movement_date": "2026-11-15T11:20:00Z",
  "reason_id": "018f3a2b-3333-7000-8000-000000000001",
  "reference": "Cliente: Constructora del Norte - Guía 001-4521",
  "lines": [
    {
      "variant_id": "018f3a2b-5555-7000-8000-000000000020",
      "quantity": 3,
      "observation": "Despacho urgente autorizado por gerencia; camión con reposición llega a las 2 pm"
    }
  ]
}
```

#### Transacción Atómica
```sql
BEGIN;
SELECT quantity FROM stock_balances
WHERE variant_id = '018f3a2b-5555-7000-8000-000000000020'
  AND warehouse_id = '018f3a2b-2222-7000-8000-000000000002'
FOR UPDATE;
-- Saldo actual = 1. Solicitado = 3. Nuevo saldo = -2.
-- Verificación: allow_negative_stock = true, usuario tiene salida_sin_stock y observation IS NOT NULL -> permitido

UPDATE stock_balances
SET quantity = quantity - 3, updated_at = NOW()
WHERE variant_id = '018f3a2b-5555-7000-8000-000000000020'
  AND warehouse_id = '018f3a2b-2222-7000-8000-000000000002';

INSERT INTO movement_documents (id, warehouse_id, type, reference, movement_date, created_by)
VALUES ('018f3a2b-9999-7000-8000-000000000104', '018f3a2b-2222-7000-8000-000000000002', 'salida', 'Cliente: Constructora del Norte - Guía 001-4521', NOW(), '018f3a2b-0000-7000-8000-000000000003');

INSERT INTO movement_lines (id, document_id, document_type, line_number, variant_id, direction, quantity, is_below_zero, observation)
VALUES ('018f3a2b-aaaa-7000-8000-000000000204', '018f3a2b-9999-7000-8000-000000000104', 'salida', 1, '018f3a2b-5555-7000-8000-000000000020', 'salida', 3, true, 'Despacho urgente autorizado por gerencia; camión con reposición llega a las 2 pm');

-- Apertura de alerta operacional
INSERT INTO alerts (warehouse_id, variant_id, type, status, message)
VALUES ('018f3a2b-2222-7000-8000-000000000002', '018f3a2b-5555-7000-8000-000000000020', 'negative_stock', 'open', 'Stock negativo: -2 planchas tras salida de venta');

-- Encolado en Outbox para notificación
INSERT INTO outbox (event_type, payload)
VALUES ('inventory.stock_below_zero', '{"warehouse_id":"018f3a2b-2222-7000-8000-000000000002","variant_id":"018f3a2b-5555-7000-8000-000000000020","quantity":-2}');

COMMIT;
```

#### Errores Posibles en el Flujo B
| Código de Error | HTTP | Mensaje para el Usuario | Causa / Comportamiento UI |
| --- | --- | --- | --- |
| `insufficient_stock` | 409 | "No hay stock suficiente de {producto} en {sede}. Disponible: {d}; solicitado: {s}." | `allow_negative_stock = false` y saldo insuficiente. |
| `negative_stock_forbidden` | 403 | "Tu rol no tiene permiso para registrar salidas que dejen el stock en negativo. Solicita a Ventas o a un Administrador registrar esta salida." | Rol Encargado intenta registrar una salida que dejaría el saldo `< 0`. |
| `observation_required` | 422 | "Debes registrar una observación cuando la salida deja el stock en negativo." | `allow_negative_stock = true`, saldo queda `< 0`, pero no se envió `observation`. La UI hace auto-scroll y enfoca el campo de observación con borde rojo. |
| `reason_required` | 422 | "Selecciona un motivo para la salida, el ajuste o la merma." | Falta seleccionar motivo en la salida. |

---

## 4. Flujo C: Transferencia entre Sedes (Paita → Talara)

Despacho de **15 tablones de Cedro 2" × 6" × 12'** desde **Paita** hacia **Talara**.  
- En Talara, el personal de **Ventas** recibe físicamente la carga y constata que **14 llegaron conformes y 1 llegó roto**.  
- Subflujo alternativo: anulación del despacho antes de ser recibido.

```mermaid
sequenceDiagram
    autonumber
    actor E as Encargado Paita
    actor V as Ventas Talara
    participant API as TransferHandler
    participant UC as TransferUseCases
    participant DB as PostgreSQL (Tx)

    Note over E,DB: PASO 1: DESPACHO EN PAITA
    E->>API: POST /api/v1/transfers (15 tablones Cedro Paita->Talara)
    API->>UC: DispatchTransfer()
    UC->>DB: Lock stock Paita -> Descuenta 15
    UC->>DB: INSERT transfers (status='despachada')
    UC->>DB: INSERT transfer_lines (source_movement_line_id=ref_ingreso)
    DB-->>API: Transferencia despachada (código TR-2026-0042)

    alt ESCENARIO A: RECEPCIÓN CON DIFERENCIA EN TALARA
        Note over V,DB: PASO 2: RECEPCIÓN EN DESTINO
        V->>API: POST /api/v1/transfers/TR-2026-0042/receive (14 ok, 1 dañado)
        API->>UC: ReceiveTransfer()
        UC->>DB: Lock stock Talara -> Suma +14
        UC->>DB: UPDATE transfer_lines (received=14, reason='danado', obs=...)
        UC->>DB: UPDATE transfers (status='recibida')
        UC->>DB: INSERT movement_lines entrada (source_entry_line_id=ref_ingreso)
        DB-->>API: 200 OK (Recibida con diferencia registrada)
    else ESCENARIO B: ANULACIÓN EN ORIGEN
        Note over E,DB: ANULACIÓN ANTES DE RECIBIR
        E->>API: POST /api/v1/transfers/TR-2026-0042/cancel
        API->>UC: CancelTransfer()
        UC->>DB: Check status == 'despachada'
        UC->>DB: Lock stock Paita -> Suma +15 (movimiento inverso)
        UC->>DB: UPDATE transfers (status='anulada')
        DB-->>API: 200 OK (Transferencia anulada)
    end
```

---

### C.1 Despacho desde Sede Origen (Paita)

#### Petición HTTP
```http
POST /api/v1/transfers HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_encargado_paita>
Idempotency-Key: d4e5f6a7-b8c9-0d1e-2f3a-4b5c6d7e8f90
Content-Type: application/json

{
  "origin_warehouse_id": "018f3a2b-1111-7000-8000-000000000001",
  "destination_warehouse_id": "018f3a2b-3333-7000-8000-000000000003",
  "observation": "Envío en camión plataforma placa P1A-821",
  "lines": [
    {
      "variant_id": "018f3a2b-6666-7000-8000-000000000030",
      "quantity": 15
    }
  ]
}
```

#### Comportamiento del Backend (Resolución de Costo por Referencia)
Al crear la transferencia, el caso de uso consulta el último ingreso de esa variante en Paita:
```sql
SELECT id FROM movement_lines
WHERE document_type = 'ingreso'
  AND variant_id = '018f3a2b-6666-7000-8000-000000000030'
  AND direction = 'entrada'
  AND source_entry_line_id IS NULL
ORDER BY id DESC LIMIT 1;
```
Guarda `source_movement_line_id = id_encontrado` en `transfer_lines`. **No clona un valor numérico estático.** Si dicho ingreso tenía `unit_cost IS NULL`, la transferencia sigue vinculada dinámicamente.

#### Respuesta HTTP (201 Created)
```json
{
  "data": {
    "id": "018f3a2b-8888-7000-8000-000000000501",
    "code": "TR-2026-0042",
    "origin_warehouse_id": "018f3a2b-1111-7000-8000-000000000001",
    "destination_warehouse_id": "018f3a2b-3333-7000-8000-000000000003",
    "status": "despachada",
    "lines": [
      {
        "id": "018f3a2b-7777-7000-8000-000000000601",
        "line_number": 1,
        "variant_id": "018f3a2b-6666-7000-8000-000000000030",
        "quantity_dispatched": 15,
        "quantity_received": 0
      }
    ],
    "dispatched_at": "2026-11-15T12:00:00Z",
    "created_by": "018f3a2b-0000-7000-8000-000000000004"
  }
}
```

---

### C.2 Recepción por Ventas en Talara con Diferencia (1 Dañado)

El personal de Ventas en Talara abre la aplicación móvil para recibir el camión.

#### Pasos en el celular (5 toques)
1. **Toque 1:** Entra a **"Transferencias Pendientes"**. Ve la tarjeta `TR-2026-0042` procedente de Paita.
2. **Toque 2:** Toca **"Recibir Mercadería"**. La pantalla carga las líneas con la cantidad despachada por defecto (`15`).
3. **Toque 3:** Modifica la cantidad recibida a `14`. Al detectar $14 < 15$, la pantalla despliega obligatoriamente los campos de diferencia.
4. **Toque 4:** Selecciona motivo de diferencia: `"Dañado"` y digita la observación: `"Tablón con rajadura longitudinal severa de transporte"`.
5. **Toque 5:** Toca **"Confirmar Recepción (14 conformes, 1 dañado)"**.
   - **Qué ve Ventas:** La transferencia pasa a estado `recibida`. En Talara el stock aumenta en **+14**. No ve ningún campo de costo ni monto de valorización en pantalla.

#### Petición HTTP
```http
POST /api/v1/transfers/018f3a2b-8888-7000-8000-000000000501/receive HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_ventas_talara>
Idempotency-Key: e5f6a7b8-c9d0-1e2f-3a4b-5c6d7e8f9012
Content-Type: application/json

{
  "lines": [
    {
      "line_id": "018f3a2b-7777-7000-8000-000000000601",
      "quantity_received": 14,
      "difference_reason": "danado",
      "difference_observation": "Tablón con rajadura longitudinal severa de transporte"
    }
  ]
}
```

#### Transacción Atómica
```sql
BEGIN;
-- 1. Verifica estado de la transferencia
SELECT status, destination_warehouse_id FROM transfers
WHERE id = '018f3a2b-8888-7000-8000-000000000501'
FOR UPDATE;
-- Requiere status = 'despachada' y destination_warehouse_id en user_warehouses del actor.

-- 2. Lock del saldo en la sede destino (Talara)
SELECT quantity FROM stock_balances
WHERE variant_id = '018f3a2b-6666-7000-8000-000000000030'
  AND warehouse_id = '018f3a2b-3333-7000-8000-000000000003'
FOR UPDATE;

-- 3. Aumenta stock solo por lo recibido conforme (+14)
UPDATE stock_balances
SET quantity = quantity + 14, updated_at = NOW()
WHERE variant_id = '018f3a2b-6666-7000-8000-000000000030'
  AND warehouse_id = '018f3a2b-3333-7000-8000-000000000003';

-- 4. Inserta documento de movimiento de entrada en Talara
INSERT INTO movement_documents (id, warehouse_id, type, source_type, source_id, created_by)
VALUES ('018f3a2b-9999-7000-8000-000000000105', '018f3a2b-3333-7000-8000-000000000003', 'ingreso', 'transfer', '018f3a2b-8888-7000-8000-000000000501', '018f3a2b-0000-7000-8000-000000000005');

-- 5. Inserta línea de entrada vinculada por referencia al ingreso original
INSERT INTO movement_lines (
  id, document_id, document_type, line_number, variant_id, direction, quantity, source_entry_line_id
)
VALUES (
  '018f3a2b-aaaa-7000-8000-000000000205',
  '018f3a2b-9999-7000-8000-000000000105',
  'ingreso',
  1,
  '018f3a2b-6666-7000-8000-000000000030',
  'entrada',
  14,
  (SELECT source_movement_line_id FROM transfer_lines WHERE id = '018f3a2b-7777-7000-8000-000000000601')
);

-- 6. Actualiza líneas de transferencia con la diferencia
UPDATE transfer_lines
SET quantity_received = 14,
    difference_reason = 'danado',
    difference_observation = 'Tablón con rajadura longitudinal severa de transporte'
WHERE id = '018f3a2b-7777-7000-8000-000000000601';

-- 7. Marca transferencia como recibida
UPDATE transfers
SET status = 'recibida',
    receive_document_id = '018f3a2b-9999-7000-8000-000000000105',
    received_at = NOW(),
    received_by = '018f3a2b-0000-7000-8000-000000000005'
WHERE id = '018f3a2b-8888-7000-8000-000000000501';

COMMIT;
```

#### Respuesta HTTP (200 OK)
```json
{
  "data": {
    "id": "018f3a2b-8888-7000-8000-000000000501",
    "code": "TR-2026-0042",
    "status": "recibida",
    "lines": [
      {
        "id": "018f3a2b-7777-7000-8000-000000000601",
        "quantity_dispatched": 15,
        "quantity_received": 14,
        "difference_reason": "danado",
        "difference_observation": "Tablón con rajadura longitudinal severa de transporte"
      }
    ],
    "received_at": "2026-11-15T15:30:00Z",
    "received_by": "018f3a2b-0000-7000-8000-000000000005"
  }
}
```

---

### C.3 Anulación de Transferencia antes de ser Recibida

El camión de Paita sufre un desperfecto mecánico antes de partir y la mercadería se reingresa al almacén de Paita.

#### Petición HTTP
```http
POST /api/v1/transfers/018f3a2b-8888-7000-8000-000000000501/cancel HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_encargado_paita>
Idempotency-Key: f6a7b8c9-d01e-2f3a-4b5c-6d7e8f901234
Content-Type: application/json

{
  "observation": "Camión averiado antes de salir de Paita; mercadería descargada nuevamente"
}
```

#### Transacción Atómica
1. Verifica `status = 'despachada'`. Si ya fue recibida: falla inmediatamente con `409 cannot_cancel_received_transfer`.
2. Inserta documento de movimiento `type = 'inverso'` en Paita.
3. Inserta línea de entrada en Paita por las 15 piezas despachadas, vinculada con `reversal_of_line_id` a la línea de salida del despacho.
4. Suma `quantity += 15` en `stock_balances` de Paita.
5. Actualiza `transfers`: `status = 'anulada'`, `cancel_document_id = id_inverso`, `cancelled_by`, `cancelled_at`.

---

### C.4 Caso Crítico de Concurrencia: Recepción y Anulación Simultáneas

Ocurre cuando el Encargado en Paita decide presionar *"Anular transferencia"* casi al mismo milisegundo en que Ventas en Talara presiona *"Confirmar Recepción"*.

#### Mecánica de Exclusión Mutua en PostgreSQL
Ambos endpoints inician su caso de uso tomando un bloqueo exclusivo de fila:
```sql
SELECT status, destination_warehouse_id, origin_warehouse_id FROM transfers
WHERE id = '018f3a2b-8888-7000-8000-000000000501'
FOR UPDATE;
```
1. **Carrera por el Lock:** Una de las dos transacciones adquiere primero el lock en la tabla `transfers`; la otra queda suspendida en cola esperando la liberación.
2. **Si Gana la Recepción:**
   - La recepción verifica `status = 'despachada'`.
   - Suma stock en Talara (+14), registra documento y marca `status = 'recibida'`.
   - Hace `COMMIT` y libera el lock.
   - La transacción de anulación despierta, lee la fila actualizada que ahora tiene `status = 'recibida'`.
   - La condición de anulación falla y aborta con rollback devolviendo:
     ```json
     {
       "error": {
         "code": "cannot_cancel_received_transfer",
         "message": "Una transferencia recibida no se puede anular. Corrige con un ajuste.",
         "request_id": "req-cancel-race-01"
       }
     }
     ```
3. **Si Gana la Anulación:**
   - La anulación verifica `status = 'despachada'`.
   - Devuelve stock a Paita (+15), registra movimiento inverso y marca `status = 'anulada'`.
   - Hace `COMMIT` y libera el lock.
   - La transacción de recepción despierta, lee `status = 'anulada'`.
   - La condición de recepción falla y aborta con rollback devolviendo:
     ```json
     {
       "error": {
         "code": "invalid_transition",
         "message": "La transferencia no está en el estado necesario para esta acción.",
         "request_id": "req-receive-race-02"
       }
     }
     ```
4. **Garantía:** Es matemáticamente imposible que la mercadería se duplique o desaparezca. La prueba automatizada `transfer_concurrency_test.go` valida este escenario con 20 ejecuciones concurrentes simultáneas.

#### Errores Posibles en el Flujo C
| Código de Error | HTTP | Mensaje para el Usuario | Causa / Comportamiento UI |
| --- | --- | --- | --- |
| `invalid_transition` | 409 | "La transferencia no está en el estado necesario para esta acción." | Intentar recibir una transferencia que ya fue anulada o ya recibida. |
| `cannot_cancel_received_transfer` | 409 | "Una transferencia recibida no se puede anular. Corrige con un ajuste." | El usuario presiona anular pero destino ya confirmó la recepción. |
| `validation_error` | 422 | "Debes especificar el motivo de la diferencia cuando lo recibido es menor a lo despachado." | Si `quantity_received < quantity_dispatched` y no se selecciona `difference_reason`. |

---

## 4. Flujo D: Corte de Madera y Registro de Merma

Transformación física de una pieza en retazos. Se realiza en sede **Talara**.

---

### D.1 Corte Exacto: 1 Tablón de 10 pies → 1 de 6 pies + 1 de 4 pies

- **Pieza origen (Salida):** 1 tablón Tornillo 2" × 8" × 10' ($\text{Volumen} = 13.3333\text{ PT}$).
- **Piezas destino (Entradas):**
  - 1 tablón Tornillo 2" × 8" × 6' ($\frac{2 \times 8 \times 6}{12} = 8.0000\text{ PT}$).
  - 1 tablón Tornillo 2" × 8" × 4' ($\frac{2 \times 8 \times 4}{12} = 5.3333\text{ PT}$).
- **Balance de volumen:** $8.0000 + 5.3333 = 13.3333\text{ PT}$. **Merma: 0.00 PT.**

#### Pasos en el celular (4 toques)
1. **Toque 1:** En operaciones especiales, toca **"Corte"**.
2. **Toque 2:** En la sección "Pieza original", selecciona `Tornillo 2" x 8" x 10'` y cantidad `1`.
3. **Toque 3:** En "Retazos obtenidos", añade dos líneas: `Tornillo 2" x 8" x 6'` (qty: 1) y `Tornillo 2" x 8" x 4'` (qty: 1).
4. **Toque 4:** Toca **"Confirmar Corte (Balance exacto)"**.
   - **Qué ve el usuario:** Saldo de 10' resta 1; saldos de 6' y 4' suman 1 cada uno.

#### Petición HTTP
```http
POST /api/v1/inventory/movements/cut HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_encargado_talara>
Idempotency-Key: a7b8c9d0-1e2f-3a4b-5c6d-7e8f90123456
Content-Type: application/json

{
  "warehouse_id": "018f3a2b-3333-7000-8000-000000000003",
  "movement_date": "2026-11-15T16:00:00Z",
  "source_variant_id": "018f3a2b-4444-7000-8000-000000000010",
  "source_quantity": 1,
  "cuts": [
    {
      "variant_id": "018f3a2b-4444-7000-8000-000000000011",
      "quantity": 1
    },
    {
      "variant_id": "018f3a2b-4444-7000-8000-000000000012",
      "quantity": 1
    }
  ]
}
```

#### Transacción Atómica
1. **Bloqueo ordenado por `variant_id`:**
   ```sql
   SELECT variant_id, quantity FROM stock_balances
   WHERE warehouse_id = '018f3a2b-3333-7000-8000-000000000003'
     AND variant_id IN (
       '018f3a2b-4444-7000-8000-000000000010',
       '018f3a2b-4444-7000-8000-000000000011',
       '018f3a2b-4444-7000-8000-000000000012'
     )
   ORDER BY variant_id ASC
   FOR UPDATE;
   ```
2. **Actualización de saldos en la misma Tx:**
   - Descuenta 1 pieza de la variante de 10'.
   - Suma 1 pieza a la variante de 6'.
   - Suma 1 pieza a la variante de 4'.
3. **Registro de documentos y líneas vinculadas:**
   - Documento `movement_documents` con `type = 'corte'`.
   - Línea 1 (salida): `direction = 'salida'`, `quantity = 1`.
   - Línea 2 (entrada): `direction = 'entrada'`, `quantity = 1`, `parent_line_id = linea_1.id`.
   - Línea 3 (entrada): `direction = 'entrada'`, `quantity = 1`, `parent_line_id = linea_1.id`.

---

### D.2 Corte con Merma y Validación de Exceso

- **Pieza origen (Salida):** 1 tablón Tornillo 2" × 8" × 10' ($13.3333\text{ PT}$).
- **Piezas destino (Entradas):** 1 tablón Tornillo 2" × 8" × 8' ($10.6667\text{ PT}$).
- **Merma resultante:** $13.3333 - 10.6667 = 2.6667\text{ PT}$ (equivalente a 2 pies lineales descartados por nudo rajado).

#### Regla de Negocio
Cuando la suma de volumen de entrada es menor al volumen de salida, el sistema exige:
1. `waste_reason_id`: motivo de merma configurado (ej. *"Nudo / Rajadura"*).
2. `waste_observation`: texto descriptivo si el motivo lo requiere.

#### Petición HTTP
```http
POST /api/v1/inventory/movements/cut HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_encargado_talara>
Idempotency-Key: b8c9d01e-2f3a-4b5c-6d7e-8f9012345678
Content-Type: application/json

{
  "warehouse_id": "018f3a2b-3333-7000-8000-000000000003",
  "movement_date": "2026-11-15T16:15:00Z",
  "source_variant_id": "018f3a2b-4444-7000-8000-000000000010",
  "source_quantity": 1,
  "waste_reason_id": "018f3a2b-3333-7000-8000-000000000005",
  "waste_observation": "Despunte de 2 pies por nudo con rajadura en el extremo",
  "cuts": [
    {
      "variant_id": "018f3a2b-4444-7000-8000-000000000013",
      "quantity": 1
    }
  ]
}
```

#### Caso de Rechazo por Exceso de Retazos
Si el usuario por error intenta ingresar dos retazos de 6 pies ($8.0000 + 8.0000 = 16.0000\text{ PT}$) a partir del tablón de 10 pies ($13.3333\text{ PT}$):

```json
{
  "error": {
    "code": "cut_volume_exceeded",
    "message": "Los retazos superan el volumen o área de la pieza original. Revisa las medidas.",
    "details": [
      {
        "issue": "cut_volume_exceeded",
        "source_volume_pt": "13.3333",
        "cuts_volume_pt": "16.0000"
      }
    ],
    "request_id": "req-cut-error-01"
  }
}
```

---

## 5. Flujo E: Carga Inicial por Importación

Apertura de inventario en la sede **Talara** mediante carga de archivo Excel/CSV.

```mermaid
sequenceDiagram
    autonumber
    actor A as Administrativo / Dueño
    participant UI as Frontend Angular
    participant API as ImportHandler
    participant UC as ImportUseCases
    participant DB as PostgreSQL

    A->>UI: Descarga plantilla oficial e ingresa stock físico
    A->>UI: Sube archivo XLSX/CSV
    UI->>API: POST /api/v1/imports/batches (Multipart)
    API->>UC: ValidateImport()
    UC->>DB: Calcula SHA-256 e inserta batch ('validando')
    UC->>DB: Parsea filas en import_batch_rows
    alt Existen filas con error
        UC->>DB: UPDATE batch status = 'fallido'
        API-->>UI: 200 OK (Reporte con filas erróneas resaltadas)
        UI-->>A: Muestra tabla con errores específicos para corregir
    else Todas las filas válidas
        UC->>DB: UPDATE batch status = 'vista_previa'
        API-->>UI: 200 OK (Resumen: N variantes, 0 errores)
        UI-->>A: Muestra vista previa con botón "Confirmar Apertura"
        A->>UI: Toca "Confirmar Apertura"
        UI->>API: POST /api/v1/imports/batches/{id}/confirm
        API->>UC: ConfirmImport()
        UC->>DB: BEGIN TX
        UC->>DB: Bloqueo de variantes y creación de documento 'apertura'
        UC->>DB: Carga stock_balances (unit_cost obligatorio en apertura)
        UC->>DB: UPDATE batch status = 'confirmado'
        UC->>DB: COMMIT TX
        API-->>UI: 200 OK (Apertura exitosa)
    end
```

---

### E.1 Descarga de Plantilla y Subida del Archivo

- La plantilla oficial contiene las columnas: `tipo_producto`, `codigo_producto`, `atributos_json`, `cantidad`, `costo_unitario` (opcional).
- **Costo unitario opcional:** si `costo_unitario` se deja vacío o en blanco, la apertura se registra válidamente con `unit_cost IS NULL`. Dichas líneas **NO** van a la bandeja de ingresos pendientes: se visualizan exclusivamente en la vista separada *"Apertura sin costo"* para ser completadas una sola vez desde `NULL` por Dueño o Administrativo en sus sedes asignadas.

#### Petición HTTP (Upload)
```http
POST /api/v1/imports/batches HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_administrativo>
Content-Type: multipart/form-data; boundary=----WebKitFormBoundaryXYZ

------WebKitFormBoundaryXYZ
Content-Disposition: form-data; name="warehouse_id"

018f3a2b-3333-7000-8000-000000000003
------WebKitFormBoundaryXYZ
Content-Disposition: form-data; name="business_date"

2026-11-15
------WebKitFormBoundaryXYZ
Content-Disposition: form-data; name="file"; filename="apertura_talara.xlsx"
Content-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet

<binary_data>
------WebKitFormBoundaryXYZ--
```

---

### E.2 Validación con Errores por Fila

Si el archivo contiene inconsistencias, el backend no rechaza con un 500 ni hace una importación parcial: rechaza todo el lote y reporta los errores por fila.

#### Respuesta HTTP con Errores (200 OK - Batch Fallido)
```json
{
  "data": {
    "batch_id": "018f3a2b-9999-7000-8000-000000000701",
    "status": "fallido",
    "file_name": "apertura_talara.xlsx",
    "total_rows": 120,
    "valid_rows": 118,
    "error_rows": 2,
    "errors": [
      {
        "row_number": 14,
        "raw_data": "Tornillo | 2\" | 8\" | diez | 50 | 8.50",
        "error_code": "validation_error",
        "error_message": "El atributo 'largo' debe ser numérico (recibido: 'diez')."
      },
      {
        "row_number": 42,
        "raw_data": "Cedro | 2\" | 6\" | 12' | -20 | 11.50",
        "error_code": "validation_error",
        "error_message": "La cantidad debe ser un entero positivo mayor a cero (recibido: '-20')."
      }
    ]
  }
}
```

#### Experiencia Mobile
La UI muestra una pantalla de diagnóstico:
- Cabecera roja: *"Se encontraron 2 errores en el archivo"*.
- Lista de errores interactiva: cada fila muestra el número de fila del Excel y el campo a corregir.
- Botón *"Subir archivo corregido"*.

---

### E.3 Vista Previa y Confirmación Atómica

Cuando el archivo es corregido y subido nuevamente, el lote pasa al estado `vista_previa`.

#### Respuesta HTTP (200 OK - Vista Previa)
```json
{
  "data": {
    "batch_id": "018f3a2b-9999-7000-8000-000000000702",
    "status": "vista_previa",
    "file_name": "apertura_talara_v2.xlsx",
    "total_rows": 120,
    "valid_rows": 120,
    "error_rows": 0,
    "summary": {
      "total_pieces": 2450,
      "total_volume_pt": "32150.0000",
      "total_cost": "273275.00"
    }
  }
}
```

#### Confirmación Definitiva
El usuario toca el botón **"Confirmar Carga Inicial"**.

```http
POST /api/v1/imports/batches/018f3a2b-9999-7000-8000-000000000702/confirm HTTP/1.1
Host: api.madererasjt.pe
Authorization: Bearer <jwt_administrativo>
Idempotency-Key: c9d01e2f-3a4b-5c6d-7e8f-901234567890
```

#### Transacción Atómica
1. Verifica que ninguna variante del archivo ya tenga una apertura en esa sede. Si alguna ya fue abierta, la transacción aborta con `409 opening_already_exists`.
2. Inserta documento `movement_documents` con `type = 'apertura'`.
3. Inserta las 120 líneas de entrada en `movement_lines` con `document_type = 'apertura'` y su `unit_cost` respectivo.
4. Inicializa o actualiza `stock_balances` sumando las cantidades.
5. Actualiza `import_batches`: `status = 'confirmado'`, `confirmed_at = NOW()`, `confirmed_by = actor.id`.

---

## 6. Flujo F: Doble Toque desde el Celular y Clave de Idempotencia

En zonas de baja cobertura (p. ej. patio de aserradero o almacén con paredes metálicas), un usuario presiona repetidamente el botón de confirmación debido a la latencia de red.

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuario
    participant FE as Frontend (Signals Store)
    participant B1 as API Request 1
    participant B2 as API Request 2 (Doble Toque)
    participant DB as PostgreSQL

    Note over U,FE: Al abrir el formulario se crea idempotency_key = UUIDv4
    U->>FE: Primer toque en "Confirmar Salida"
    FE->>B1: POST /api/v1/movements/exit [Idempotency-Key: uuid-aaa]
    FE->>FE: State status = 'saving' (deshabilita botón)
    
    U->>FE: Segundo toque rápido (antes de refrescar UI)
    FE->>B2: POST /api/v1/movements/exit [Idempotency-Key: uuid-aaa] (Misma clave)

    Note over B1,DB: Request 1 procesa normalmente
    B1->>DB: BEGIN TX
    B1->>DB: pg_advisory_xact_lock('idempotency:uuid-aaa')
    B1->>DB: SELECT FROM idempotency_keys WHERE key='uuid-aaa' (No existe)
    
    Note over B2,DB: Request 2 intenta tomar el mismo lock
    B2->>DB: BEGIN TX
    B2->>DB: pg_advisory_xact_lock('idempotency:uuid-aaa') -> ESPERA EN COLA...

    B1->>DB: Ejecuta mutación de stock e inserta documento
    B1->>DB: INSERT INTO idempotency_keys (key, status_code=201, response_body=JSON)
    B1->>DB: COMMIT TX (Libera el advisory lock)
    B1-->>FE: 201 Created (Movimiento 101)

    Note over B2,DB: Request 2 despierta tras el commit de Request 1
    B2->>DB: SELECT FROM idempotency_keys WHERE key='uuid-aaa' -> ¡EXISTE!
    B2->>DB: ROLLBACK TX (No re-ejecuta ninguna lógica de negocio)
    B2-->>FE: 201 Created (Devuelve copia idéntica del JSON guardado)
```

---

### F.1 Ciclo de Vida en el Frontend (Signals Store)

```typescript
// inventory-exit.store.ts
@Injectable()
export class ExitStore {
  private readonly idempotencyService = inject(IdempotencyService);
  
  // Clave generada al inicializar el formulario
  readonly currentIdempotencyKey = signal<string>(this.idempotencyService.generateKey());
  readonly status = signal<'idle' | 'saving' | 'success' | 'error'>('idle');

  // Si el usuario modifica cualquier campo del formulario tras un error, se renueva la clave
  onFormValueChanged(): void {
    if (this.status() === 'error') {
      this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
      this.status.set('idle');
    }
  }

  async submitExit(formValue: ExitFormValue): Promise<void> {
    if (this.status() === 'saving') {
      return; // Protección de software en el cliente contra doble clic local
    }

    this.status.set('saving');
    const key = this.currentIdempotencyKey();

    try {
      const response = await this.http.post<MovementResponse>(
        '/api/v1/inventory/movements/exit',
        formValue,
        { headers: { 'Idempotency-Key': key } }
      );
      this.status.set('success');
      // Al tener éxito, se genera una clave fresca para la siguiente operación
      this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
    } catch (err) {
      this.status.set('error');
      // En fallos de red o 503, la clave SE CONSERVA intacta para el reintento del mismo payload.
      // Si el usuario edita el formulario, onFormValueChanged() generará una nueva clave.
    }
  }
}
```

---

### F.2 Manejo Concurrente en PostgreSQL

```sql
-- Función ejecutada en el repositorio al iniciar el caso de uso:
CREATE OR REPLACE FUNCTION process_idempotency_begin(
    p_user_id UUID,
    p_operation TEXT,
    p_key TEXT,
    p_payload_hash TEXT
) RETURNS TABLE (
    is_completed BOOLEAN,
    status_code INT,
    response_body JSONB
) AS $$
DECLARE
    v_record RECORD;
BEGIN
    -- 1. Lock consultivo a nivel de transacción
    PERFORM pg_advisory_xact_lock(hashtext('idempotency:' || p_key));

    -- 2. Búsqueda de ejecución previa
    SELECT * INTO v_record FROM idempotency_keys
    WHERE user_id = p_user_id AND operation = p_operation AND key = p_key;

    IF FOUND THEN
        IF v_record.payload_hash <> p_payload_hash THEN
            -- Misma clave con distinto cuerpo: intento de colisión
            RAISE EXCEPTION 'idempotency_key_reused';
        END IF;
        
        -- Retorna respuesta almacenada sin volver a ejecutar
        RETURN QUERY SELECT true, v_record.status_code, v_record.response_body;
        RETURN;
    END IF;

    -- Primera vez: permite continuar la ejecución
    RETURN QUERY SELECT false, NULL::INT, NULL::JSONB;
END;
$$ LANGUAGE plpgsql;
```

---

## 7. Matriz de Errores por Flujo

| Flujo | Código de Error | Estado HTTP | Mensaje Base en Español | Reacción en Pantalla Móvil |
| --- | --- | --- | --- | --- |
| **A** | `unit_cost_not_allowed` | 422 | "Tu rol no registra el costo en el ingreso. El costo quedará pendiente para que lo complete un administrador." | Remueve campo de costo y enfoca botón de envío. |
| **A** | `cost_already_completed` | 409 | "Esta línea ya tiene un costo registrado. Si necesitas corregirlo, usa un ajuste de costo." | Refresca la lista de pendientes y la retira de vista. |
| **A** | `warehouse_out_of_scope` | 403 | "No tienes acceso a la sede seleccionada." | Redirige al selector de sede permitida. |
| **B** | `insufficient_stock` | 409 | "No hay stock suficiente de {producto} en {sede}. Disponible: {d}; solicitado: {s}." | Modal interactivo: *"Ajustar a disponible"* o *"Ver sedes"*. |
| **B** | `negative_stock_forbidden` | 403 | "Tu rol no tiene permiso para registrar salidas que dejen el stock en negativo. Solicita a Ventas o a un Administrador registrar esta salida." | Alerta de permiso faltante para Encargado. |
| **B** | `observation_required` | 422 | "Debes registrar una observación cuando la salida deja el stock en negativo." | Scroll automático al campo observación con borde rojo. |
| **C** | `invalid_transition` | 409 | "La transferencia no está en el estado necesario para esta acción." | Refresca bandeja de transferencias automáticamente. |
| **C** | `cannot_cancel_received_transfer` | 409 | "Una transferencia recibida no se puede anular. Corrige con un ajuste." | Muestra alerta informativa: *"Destino ya confirmó recepción"*. |
| **D** | `cut_volume_exceeded` | 422 | "Los retazos superan el volumen o área de la pieza original. Revisa las medidas." | Alerta de cálculo: muestra desglose de PT entrada vs PT salida. |
| **D** | `reason_required` | 422 | "Selecciona un motivo para la merma del corte." | Enfoca el selector de motivo de merma. |
| **E** | `opening_already_exists` | 409 | "Esta variante ya tiene una apertura en esta sede. Usa un ajuste o un ingreso; no se reimporta." | Señala la fila del archivo Excel con apertura preexistente. |
| **F** | `idempotency_key_reused` | 409 | "La clave de idempotencia ya se usó con otros datos. Recarga la operación." | Limpia formulario, genera nuevo UUID y solicita reenvío. |
| **Todos**| `concurrent_conflict` | 503 | "No pudimos completar la operación por un cambio simultáneo. Intenta nuevamente." | Botón *"Reintentar"* automático que reutiliza la misma clave. |
