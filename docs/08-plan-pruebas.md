# Documento 08: Plan Integral de Pruebas y Calidad

**Proyecto:** Sistema de Control de Inventario y Trazabilidad — Maderera San Judas Tadeo  
**Versión:** 1.0.0  
**Fecha:** Noviembre 2026  
**Estado:** Propuesta de Fase 0 (Plan de Pruebas y Aseguramiento de Calidad)

---

## 1. Pirámide de Pruebas y Niveles de Verificación

La estrategia de pruebas sigue una arquitectura piramidal estricta, priorizando pruebas unitarias rápidas de lógica de negocio y pruebas de integración transaccionales sobre una base de datos real, complementadas por un conjunto enfocado de pruebas End-to-End móviles para los flujos críticos.

```mermaid
flowchart TD
    subgraph Piramide ["Pirámide de Pruebas del Sistema"]
        E2E["E2E Móvil (Playwright - Viewport 375x667)<br>4 Flujos Críticos de Patio y Tienda (~5%)"]
        API["Pruebas de Contrato y API (Chi + httptest)<br>Endpoints, DTOs, RBAC y Ocultamiento de Costos (~15%)"]
        Integration["Integración con BD Real (Testcontainers + PostgreSQL 16)<br>Casos de uso, concurrencia, bloqueos y roles migrator/app (~30%)"]
        FrontendUnit["Pruebas Unitarias Frontend (Angular + Signals)<br>Stores reactivos, formularios y renovador de idempotencia (~20%)"]
        DomainUnit["Pruebas Unitarias de Dominio Puro (Go testing)<br>Pie tablar, m³, conversiones nominales e invariantes (~30%)"]
    end

    DomainUnit --> FrontendUnit
    FrontendUnit --> Integration
    Integration --> API
    API --> E2E
```

### 1.1 Niveles de Prueba

1. **Nivel 1: Dominio Puro (Unitarias en Go):**
   - **Objetivo:** Validar fórmulas matemáticas, reglas de cálculo de volumen, validaciones de atributos y transformaciones de estado sin dependencias externas (sin I/O, sin BD).
   - **Velocidad:** < 1 segundo para toda la suite.
   - **Ubicación:** `backend/internal/*/domain/*_test.go`.

2. **Nivel 2: Casos de Uso y Repositorios (Integración con Base de Datos Real):**
   - **Objetivo:** Validar transacciones atómicas, bloqueos `SELECT ... FOR UPDATE`, orden de locking, migraciones, disparadores y control de concurrencia.
   - **Entorno:** `testcontainers-go` instanciando un contenedor real de `postgres:16-alpine` con la extensión `btree_gist` y la separación de roles `maderera_migrator` (DDL) y `maderera_app` (DML).
   - **Ubicación:** `backend/tests/integration/*/*_test.go`.

3. **Nivel 3: API y Autorización (Contrato HTTP):**
   - **Objetivo:** Validar códigos HTTP, serialización JSON, validación de DTOs, middleware de revocación inmediata, matriz RBAC y **omisión estricta del campo `unit_cost`** en respuestas a usuarios sin permiso.
   - **Entorno:** Servidor `httptest.Server` con router `chi` y claims JWT simulados.

4. **Nivel 4: Frontend (Unitarias e Integración de Componentes Angular):**
   - **Objetivo:** Validar stores de Signals, reactividad de formularios móviles, debounce en búsqueda de catálogo y ciclo de vida de claves de idempotencia (generación, reintento y renovación ante edición).
   - **Herramienta:** Jasmine / Karma o Jest con `@angular/core/testing`.

5. **Nivel 5: End-to-End en Viewport Móvil (Playwright):**
   - **Objetivo:** Validar la experiencia de usuario completa simulando toques táctiles en pantalla móvil (375x667 px) para los 4 flujos críticos de la maderera:
     1. Ingreso de tablones por Encargado (sin costo) y posterior completado por el Dueño.
     2. Salida de triplay por venta con referencia libre.
     3. Transferencia entre sedes con recepción y reporte de piezas dañadas.
     4. Carga inicial de inventario por importación de archivo Excel.

#### Justificación de la Herramienta E2E: Playwright
Se incorpora **Playwright** como única dependencia externa de pruebas por las siguientes razones técnicas:
- **Emulación Móvil Nativa de Primer Nivel:** Emula con precisión viewports móviles (`iPhone SE`, `Pixel 7`), densidad de píxeles (DPI) y eventos táctiles (`tap`, `swipe`), reflejando la operación real en patio.
- **Sin Dependencias de Java ni Selenium:** Se instala como paquete npm en el frontend (`npm install -D @playwright/test`), ejecutándose headless en CI en menos de 2 minutos.
- **Trazabilidad Forense Completa:** Genera capturas de pantalla automáticas, trazas de red y grabación de video ante fallos, permitiendo diagnosticar inmediatamente discrepancias en los toques del operario.
- **Aislamiento de Contexto:** Cada prueba corre en un contexto de navegador limpio con cookies y almacenamiento local aislados.

---

## 2. Matriz de Trazabilidad: Reglas del Negocio e Invariantes

Cada decisión de la Sección 1 e invariante de la Sección 2 del `PLAN_FASES.md` se encuentra mapeada a una prueba automatizada con nombre y archivo específico:

| Ref. PLAN | Regla / Invariante de Negocio | Nombre de la Prueba Automatizada | Archivo de Prueba |
| --- | --- | --- | --- |
| **Sec 1.1** | Medidas nominales en pulgadas y largo en pies | `TestMeasurement_CalculateBoardFeet_Precision` | `backend/internal/catalog/domain/measurement_test.go` |
| **Sec 1.2** | Pie tablar por pieza: `(E" × A" × L') / 12` | `TestMeasurement_CalculateBoardFeet_Precision` | `backend/internal/catalog/domain/measurement_test.go` |
| **Sec 1.3** | m³ derivado: `pie tablar / 423.776` en constante única | `TestMeasurement_BidirectionalConversion_Exactness` | `backend/internal/catalog/domain/measurement_test.go` |
| **Sec 1.4** | Precisión con `numeric`, stock en enteros, volumen derivado | `TestVariantStock_IntegerPiecesAndDerivedVolume` | `backend/internal/inventory/domain/stock_balance_test.go` |
| **Sec 1.5** | Precios en soles por pie tablar, m³ derivado e historial | `TestMeasurement_PricingEquivalence_WithoutPerM3Price` / `TestCatalog_PriceHistory_PostgresClock_AndAtomicAudit` | `backend/internal/catalog/domain/measurement_test.go` / `backend/tests/integration/catalog/price_history_test.go` |
| **Sec 1.6** | Encargado no digita ni ve costos; Dueño completa una sola vez | `TestCost_WarehouseKeeperPending_OwnerCompletesOnce` | `backend/tests/integration/inventory/cost_completion_test.go` |
| **Sec 1.6b**| Confidencialidad: API no devuelve `unit_cost` a Ventas/Encargado | `TestCost_VisibilityOmittedForSalesAndWarehouseKeeper` | `backend/tests/integration/inventory/cost_visibility_test.go` |
| **Sec 1.7** | Stock por variante y sede, sin lotes como unidad de stock | `TestStock_PartitionedByWarehouseAndVariantOnly` | `backend/tests/integration/inventory/stock_balance_test.go` |
| **Sec 1.8** | Operación Corte: 1 salida y N entradas atómicas | `TestCut_AtomicTransaction_MotherPieceAndChildren` | `backend/tests/integration/inventory/cut_test.go` |
| **Sec 1.9** | Inmutabilidad de movimientos; reversión por movimiento inverso | `TestMovement_ImmutableProperties_RequiresReversal` | `backend/tests/integration/inventory/reversal_test.go` |
| **Sec 1.10**| Motivos configurables con observaciones libres | `TestMovement_CustomReasonsAndObservations` | `backend/internal/inventory/domain/movement_test.go` |
| **Sec 1.11**| Venta con referencia de texto libre (cliente/guía) | `TestExit_SaleReferenceFreeText` | `backend/internal/inventory/usecases/register_exit_test.go` |
| **Sec 1.12**| Transferencias `despachada -> recibida`, diferencias y anulación | `TestTransfer_Lifecycle_DispatchReceiveCancel` | `backend/tests/integration/transfers/dispatch_receive_test.go` |
| **Sec 1.13**| Ajustes con motivo obligatorio, auditados y visibles al Dueño | `TestAdjustment_MandatoryReason_Audited` | `backend/tests/integration/inventory/adjustment_test.go` |
| **Sec 1.14**| Stock negativo controlado (marca sin stock, lista por regularizar)| `TestNegativeStock_FlaggedAndAlertedWhenAllowed` | `backend/tests/integration/inventory/negative_stock_test.go` |
| **Sec 1.14b**| Salida sin stock prohibida si configuración de sede es false | `TestNegativeStock_ForbiddenWhenDisabled` | `backend/tests/integration/inventory/negative_stock_test.go` |
| **Sec 1.15**| Apertura por importación en 2 pasos: vista previa y confirmación | `TestImport_PreviewWithRowErrors_ConfirmCreatesOpening` | `backend/tests/integration/imports/opening_test.go` |
| **Sec 1.16**| Alertas de stock mínimo por variante y sede en tabla outbox | `TestAlerts_TriggerMinStockThreshold_OutboxEnqueue` | `backend/tests/integration/notifications/alert_test.go` |
| **Sec 1.17**| Roles y alcance por sede (Paita no ve Talara) | `TestScope_WarehouseIsolation_ForbiddenAcrossWarehouses` | `backend/tests/integration/warehouses/scope_test.go` |
| **Inv 2.1** | Transacción única: movimiento + balance de stock | `TestInvariant_StockChangeAtomicWithMovementLine` | `backend/tests/integration/inventory/atomic_balance_test.go` |
| **Inv 2.2** | Solo módulo inventory escribe saldo de stock | `TestInvariant_OnlyInventoryModuleMutatesStock` | `backend/tests/integration/inventory/module_boundary_test.go` |
| **Inv 2.3** | Bloqueo ordenado por variante luego sede (sin deadlocks) | `TestInvariant_OrderedLocking_PreventsDeadlock` | `backend/tests/integration/transfers/deadlock_test.go` |
| **Inv 2.4** | Corrección de costo registrada como ajuste append-only | `TestInvariant_CostCorrectionAppendedAsAuditAdjustment` | `backend/tests/integration/inventory/cost_adjustment_test.go` |
| **Inv 2.5** | Saldo nunca < 0 si allow_negative es false | `TestInvariant_BalanceNeverBelowZero` | `backend/tests/integration/inventory/exit_concurrency_test.go` |
| **Inv 2.6** | Sede nueva se crea con un INSERT, sin cambios de código | `TestInvariant_AddNewWarehouse_DynamicExecution` | `backend/tests/integration/warehouses/new_warehouse_test.go` |
| **Inv 2.7** | Clave canónica única generada desde atributos dinámicos | `TestCanonicalKey_TablonRealExample` | `backend/internal/catalog/domain/canonical_key_test.go` |
| **Inv 2.8** | Idempotencia en operaciones críticas (doble toque) | `TestInvariant_IdempotencyKey_PreventsDuplicateMovement` | `backend/tests/integration/inventory/idempotency_test.go` |
| **Inv 2.9** | Conciliación matemática: Saldo = Suma de movimientos | `TestInvariant_Reconciliation_BalanceMatchesSum` | `backend/tests/integration/inventory/reconciliation_test.go` |
| **Inv 2.10**| Extensibilidad de catálogo: tipo de producto nuevo sin migraciones (Listonería) | `TestCatalog_Extensibility_NewProductTypePurelyWithData_AndRejectDuplicates` | `backend/tests/integration/catalog/extensibility_test.go` |

---

## 3. Pruebas de Concurrencia (Garantía Anti-Flakiness)

Las pruebas de concurrencia validan que el sistema soporte alta contención sin colisiones de stock, deadlocks ni carreras de datos.

### 3.1 Directrices para Pruebas de Concurrencia No Intermitentes (Deterministas)
- **Barreras de Sincronización:** Uso de canales `start := make(chan struct{})` y `sync.WaitGroup` para liberar a todos los hilos simultáneamente en el mismo instante.
- **Sin Sleeps Arbitrarios:** Nunca utilizar `time.Sleep` para coordinar hilos. Se coordina mediante primitivas de sincronización de Go (`sync.Mutex`, canales y `context.WithTimeout`).
- **Base de Datos Real Aislada:** Cada suite de integración corre en su propio esquema o base efímera creada por `testcontainers-go`.
- **Verificación de Invariante Final:** La aserción no depende del orden en que terminen las peticiones, sino del **estado final consolidado** en la base de datos (conservación de la masa y saldos exactos).

```go
// Patrón de prueba de concurrencia no intermitente
func runConcurrent(t *testing.T, workers int, fn func(i int) error) []error {
    t.Helper()
    errs := make([]error, workers)
    start := make(chan struct{})
    var wg sync.WaitGroup

    for i := 0; i < workers; i++ {
        wg.Add(1)
        go func(index int) {
            defer wg.Done()
            <-start // Espera a que todos los hilos estén listos
            errs[index] = fn(index)
        }(i)
    }

    close(start) // Disparo simultáneo de todos los trabajadores
    wg.Wait()
    return errs
}
```

### 3.2 Casos de Concurrencia Críticos

#### A. Dos Salidas Simultáneas sobre Saldo Límite
- **Escenario:** Stock actual de Tablón Tornillo en Paita = 5 piezas. El stock negativo está **desactivado**. Dos vendedores envían en paralelo una salida de 4 piezas cada uno.
- **Comportamiento esperado:** Gracias al bloqueo `SELECT ... FOR UPDATE` sobre `stock_balances`:
  - El primer hilo adquiere el lock, descuenta 4 piezas (saldo = 1) y hace commit.
  - El segundo hilo adquiere el lock, lee el nuevo saldo (1 pieza), detecta que 1 - 4 < 0 y **falla limpiamente** con error de negocio `422 Unprocessable Entity (insufficient_stock)`.
  - El saldo final en la base de datos es exactamente **1 pieza**.

#### B. Transferencias Cruzadas Simultáneas (Paita ↔ Talara)
- **Escenario:** En el mismo milisegundo, Paita despacha 10 piezas hacia Talara y Talara despacha 5 piezas hacia Paita de la misma variante.
- **Comportamiento esperado:** En ausencia de ordenamiento, ocurriría un deadlock (Paita bloquea sede A e intenta bloquear B, mientras Talara bloquea B e intenta bloquear A). La prueba verifica que el algoritmo de ordenamiento canónico (bloquear siempre en orden de UUID de variante, y luego por UUID de sede) elimine por completo el riesgo de deadlock en PostgreSQL. Ambas transferencias se registran exitosamente.

#### C. Corte Simultáneo sobre la Misma Pieza Madre
- **Escenario:** Dos encargados intentan registrar simultáneamente un corte sobre el mismo saldo de tablón de 10 pies disponible.
- **Comportamiento esperado:** Una transacción toma el saldo madre y lo descuenta; la segunda se serializa o recibe error de stock insuficiente si la pieza ya fue consumida.

#### D. Recepción vs. Anulación Simultánea de Transferencia
- **Escenario:** La sede destino ejecuta `POST /transfers/{id}/receive` en el exacto instante en que la sede origen ejecuta `POST /transfers/{id}/cancel`.
- **Comportamiento esperado:**
  - Ambas operaciones ejecutan `SELECT status FROM transfers WHERE id = $1 FOR UPDATE`.
  - La transacción que gane el lock cambia el estado (`recibida` o `anulada`) y hace commit.
  - La transacción perdedora lee el nuevo estado modificado y es rechazada con `409 Conflict (transfer_already_processed)` y un mensaje en español comprensible.

#### E. Idempotencia con Doble Envío Rápido (Doble Toque en Celular)
- **Escenario:** Por latencia de red móvil, el almacenero toca dos veces el botón de confirmación. Ambas peticiones viajan con la misma clave de idempotencia (`Idempotency-Key: uuid-1234`) y el mismo payload.
- **Comportamiento esperado:** La segunda petición reconoce el hash procesado y devuelve `200 OK` con la misma respuesta que la primera, sin duplicar movimientos ni alterar el stock dos veces.
- **Caso de conflicto:** Si se reutiliza la misma clave con un payload alterado, el backend devuelve `409 Conflict (idempotency_hash_mismatch)`.

#### F. Completar Costo Pendiente Dos Veces a la Vez
- **Escenario:** El Dueño y el Administrativo abren la bandeja de costos pendientes y completan el costo del mismo ingreso simultáneamente.
- **Comportamiento esperado:** La consulta `UPDATE movement_lines SET unit_cost = $1 WHERE id = $2 AND unit_cost IS NULL` solo actualiza una fila. El segundo intento actualiza 0 filas y recibe `409 Conflict (cost_already_completed)`.

---

## 4. Pruebas de Dominio con Valores Numéricos Exactos

Ubicación: `backend/internal/catalog/domain/measurement_test.go`.

### 4.1 Fórmulas y Casos de Prueba Exactos

| Caso de Prueba | Entrada Nominal | Cálculo Intermedio | Resultado Exacto | Aserción (`numeric(12,4)`) |
| --- | --- | --- | --- | --- |
| **Tablón Estándar** | 2" × 8" × 10' | `(2 × 8 × 10) / 12` | 13.333333... pt | `13.3333 pt` |
| **Listón Delgado** | 1" × 6" × 12' | `(1 × 6 × 12) / 12` | 6.0000 pt | `6.0000 pt` |
| **Tablón Grueso** | 4" × 6" × 14' | `(4 × 6 × 14) / 12` | 28.0000 pt | `28.0000 pt` |
| **Pulgada Fraccionaria (1 1/2")** | 1.5" × 4" × 8' | `(1.5 × 4 × 8) / 12` | 4.0000 pt | `4.0000 pt` |
| **Pulgada Fraccionaria (3/4")** | 0.75" × 10" × 12' | `(0.75 × 10 × 12) / 12` | 7.5000 pt | `7.5000 pt` |
| **Volumen m³ Exacto** | 423.776 pt | `423.776 / 423.776` | 1.0000 m³ | `1.0000 m³` |
| **Volumen m³ Derivado** | 13.3333 pt | `13.3333 / 423.776` | 0.031463... m³ | `0.0315 m³` (redondeo visual 2 dec: `0.03 m³`) |
| **Precio m³ Derivado** | S/ 8.50 por pt | `8.50 × 423.776` | S/ 3,602.096 | `3602.0960 PEN` (visual: `S/ 3,602.10`) |

### 4.2 Casos Límite y Validaciones de Entrada
- Medidas negativas o cero (`0" × 4" × 10'` o `-2" × 8" × 10'`): rechazadas con `ErrInvalidDimensions`.
- Espesores de triplay: validados en milímetros (ej. `4mm`, `12mm`, `18mm`), no aplican pie tablar; su unidad de stock es estrictamente `plancha`.

---

## 5. Pruebas de Fecha, Hora y Zona Horaria (`America/Lima`)

Ubicación: `backend/platform/clock/clock_test.go` y `backend/tests/integration/inventory/timezone_test.go`.

### 5.1 Desfase UTC vs. Hora Peruana (UTC-5)
PostgreSQL almacena todas las marcas de tiempo en formato `timestamptz` en UTC. Sin embargo, los reportes diarios de almacén y el kardex operan según la jornada de Piura y Talara (`America/Lima`).

```mermaid
sequenceDiagram
    autonumber
    participant Operador as Celular (Patio Paita)
    participant API as Backend Go (Clock Inyectado)
    participant DB as PostgreSQL (timestamptz UTC)

    Note over Operador,API: Hora Local Perú: 14 Nov 2026, 23:30 (UTC-5)
    Operador->>API: POST /movements (Salida de madera)
    API->>API: Clock.Now() obtiene hora en America/Lima
    API->>DB: INSERT movements (created_at = '2026-11-15 04:30:00Z')
    
    Note over Operador,API: Consulta de Kardex: "¿Qué se movió el 14 de Noviembre?"
    Operador->>API: GET /kardex?date=2026-11-14
    API->>DB: WHERE created_at >= '2026-11-14 05:00:00Z' AND created_at < '2026-11-15 05:00:00Z'
    DB-->>API: Retorna el movimiento de las 23:30
    API-->>Operador: Muestra movimiento como parte del día 14 (Conforme)
```

### 5.2 Pruebas con Reloj Inyectable (`platform/clock/Clock`)
- **Interfaz del Reloj:**
  ```go
  type Clock interface {
      Now() time.Time
  }
  ```
- **Prueba `TestMovement_NearMidnightBoundary_TimezoneConversion`:**
  - Se inyecta un reloj congelado a las `23:59:50` del 14 de Noviembre en `America/Lima`.
  - Se registra un ingreso.
  - Se comprueba que en la base de datos `created_at` sea `04:59:50` del 15 de Noviembre en UTC.
  - Se consulta el kardex del día `2026-11-14` y se valida que el movimiento aparezca en el listado de ese día comercial.

---

## 6. Pruebas de Seguridad y Controles de Acceso

Ubicación: `backend/tests/integration/identity/*_test.go` y `backend/tests/integration/inventory/cost_visibility_test.go`.

| Caso de Seguridad | Cómo se prueba | Resultado Esperado |
| --- | --- | --- |
| **Aislamiento de Sede** | Usuario asignado a Talara envía petición para mover stock en Paita. | `403 Forbidden` (`code: warehouse_out_of_scope`). |
| **Confidencialidad de Costos** | Usuario con rol Ventas o Encargado consulta `/stock`, `/kardex` o `/transfers`. | El JSON de respuesta **no contiene el atributo `unit_cost`**. Validación exhaustiva sobre el payload deserializado. |
| **Acceso a Costos Pendientes** | Usuario Ventas o Encargado llama a `GET /pending-costs`. | `403 Forbidden` (`code: permission_denied`). |
| **Revocación Inmediata de Token** | Se desactiva un usuario en la BD (`is_active = false`). Con su JWT aún vigente (emitido hace 2 min), envía una petición a `/stock`. | `401 Unauthorized` (`code: user_inactive`) en menos de 10 ms. |
| **Cierre de Sesiones en Todos los Equipos** | Usuario ejecuta `/auth/revoke-sessions` (incrementa `token_version`). Presenta JWT emitido antes del incremento. | `401 Unauthorized` (`code: session_revoked`). |
| **Rate Limiting Progresivo** | Se envían 6 peticiones con clave errónea para `dueno@madererasjt.pe` desde la IP A. Inmediatamente se envía login desde la IP B para el mismo usuario. | La IP A experimenta retardos progresivos o `429`; la IP B se autentica instantáneamente sin retardo ni bloqueo. |
| **Reutilización de Refresh Token** | Se toma un refresh token ya rotado (consumido) y se envía a `/auth/refresh`. | Se invalida de inmediato toda la cadena de sesiones del usuario, se registra alerta en `audit_log` y se retorna `401 Unauthorized`. |
| **Inmutabilidad de `audit_log`** | Conexión directa a PostgreSQL con el usuario de aplicación (`maderera_app`) intentando ejecutar `DELETE FROM audit_log` o `UPDATE audit_log`. | PostgreSQL aborta la instrucción con error de permisos (`permission denied for table audit_log`). |

### 6.1 Criterio Estricto: Ventas no recibe costos en inventario

**Regla de Negocio e Invariante de Seguridad:**
En ningún endpoint o proyección de lectura de inventario (`/stock`, `/kardex`, `/movements`, `/transfers`, `/variants`), un usuario con el rol `ventas` (ni `encargado`) podrá recibir información de costos (`unit_cost`, `cost_total`, `ppp`, `valuation` o campos análogos).

- **Comportamiento en Backend:** Los DTOs de salida para usuarios con rol `ventas` u `encargado` omiten estrictamente las claves de costo o las proyectan en `null`/omisión total según el rol verificado en el contexto de la petición.
- **Prueba de Verificación:** `TestCost_VisibilityOmittedForSalesAndWarehouseKeeper` realiza la petición autenticada con JWT de rol `ventas`, deserializa el cuerpo de la respuesta en `map[string]any` y aserta:
  1. Que ninguna clave con sufijo o nombre `cost`, `unit_cost`, `total_cost`, `ppp` esté presente en el mapa deserializado.
  2. Que el intento de acceder directamente a endpoints de administración de costos (`GET /pending-costs`, `POST /pending-costs/{id}/complete`) retorne `403 Forbidden` (`code: permission_denied`).

---

## 7. Pruebas de Importación de Apertura de Inventario

Ubicación: `backend/tests/integration/imports/opening_test.go`.

### 7.1 Archivos de Prueba en `fixtures/imports/`

1. **`apertura_valida_paita.xlsx`:**
   - Contiene 50 filas con tablones de tornillo, cedro y planchas de triplay.
   - Columnas: Tipo de Producto, Especie/Marca, Calidad, Espesor, Ancho, Largo, Cantidad, Costo Unitario (algunas con costo y otras con celda en blanco).
   - **Resultado:** Vista previa muestra 50 filas válidas, 0 errores. Al confirmar, genera el documento `apertura` y las líneas sin costo quedan marcadas en "Apertura sin costo".

2. **`apertura_con_errores_por_fila.xlsx`:**
   - Fila 3: Cantidad negativa (`-10`).
   - Fila 7: Tipo de producto inexistente ("Mármol").
   - Fila 12: Medida en centímetros en lugar de pulgadas (`20 cm`).
   - **Resultado:** La validación previa rechaza la carga, devolviendo el detalle exacto de la fila y el campo con error para que el Dueño corrija el Excel. **Ninguna fila se inserta en la base de datos**.

3. **`apertura_duplicados_mismo_archivo.xlsx`:**
   - Filas 4 y 18 declaran exactamente la misma variante para la misma sede.
   - **Resultado:** El validador detecta la duplicidad interna y advierte que deben consolidarse en una sola fila.

---

## 8. Conciliación Matemática y Job de Verificación de Saldos

Ubicación: `backend/tests/integration/inventory/reconciliation_test.go`.

### 8.1 Invariante de Saldo
Para cualquier variante y sede en cualquier instante de tiempo $T$:

$$\text{Saldo}(\text{variante}, \text{sede}) = \sum (\text{Ingresos}) - \sum (\text{Salidas}) \pm \sum (\text{Ajustes}) + \sum (\text{Apertura})$$

### 8.2 Batería de Prueba de Conciliación
1. **Flujo de Prueba:**
   - Se parte de saldo cero.
   - Se registra una apertura de 100 piezas.
   - Se registran 5 salidas por venta (total 40 piezas).
   - Se ejecuta una salida por venta sin stock de 70 piezas (activando stock negativo: saldo resultante = -10 piezas).
   - Se ejecuta un corte (salen 2 piezas de 10 pies, entran 2 de 6 pies y 2 de 4 pies).
   - Se ejecuta un ingreso de 30 piezas (regularizando el saldo negativo a +20 piezas).
2. **Ejecución del Job de Conciliación (`reconcile_stock_job`):**
   - El job ejecuta la consulta agregada directamente sobre `movement_lines` y compara con la tabla `stock_balances`.
   - Se comprueba que la discrepancia sea exactamente `0`.
3. **Detección de Manipulación Fraudulenta:**
   - La prueba simula una mutación forzada en `stock_balances` (p. ej. alterando el saldo manualmente a 99).
   - Se corre el job de verificación.
   - El job detecta la discrepancia, genera una alerta crítica de inventario en `alerts` y lo reporta en los logs estructurados.

---

## 9. Pruebas de Rendimiento y Benchmarks

### 9.1 Herramienta Elegida: Benchmarks Estándar de Go (`testing.B`)
Para no añadir herramientas pesadas ni dependencias externas complejas, se utiliza el motor nativo de benchmarking de Go (`go test -bench=. -benchmem`). Para pruebas de carga de red, se provee un script opcional con `k6` en `scripts/perf/load_test.js`.

### 9.2 Supuestos de Carga y Umbrales Máximos Aceptables (SLAs)

- **Volumen Supuesto:** Catálogo con 5,000 variantes activas por sede y un volumen diario de 500 movimientos.
- **Hardware de Prueba:** Contenedor de base de datos con 1 vCPU y 1 GB de RAM asignada.

| Operación / Endpoint | Tipo de Prueba | Umbral P95 Máximo Aceptable | Justificación Técnica |
| --- | --- | --- | --- |
| **Búsqueda de Variantes por Texto / Filtros** (`GET /variants?q=tornillo&espesor=2`) | Benchmark de Repositorio y Handler | **< 40 ms** | Uso del índice GIN en `attribute_values` y clave canónica indexada. |
| **Registro de Movimiento Transaccional** (`POST /movements`) | Concurrencia de 10 peticiones simultáneas | **< 80 ms** | Transacción corta: 1 insert en `movement_documents`, 1-5 inserts en `movement_lines`, updates sobre `stock_balances` bloqueadas por índice PK. |
| **Consulta de Kardex Paginado** (`GET /kardex?variant_id=...&limit=50`) | Benchmark sobre 10,000 líneas históricas | **< 50 ms** | Índice compuesto `idx_movement_lines_variant_warehouse_created`. |
| **Verificación de Token en Middleware** | Consulta indexada en PostgreSQL por petición | **< 0.3 ms** | Búsqueda por clave primaria en memoria (`shared_buffers`). |

---

## 10. Datos de Prueba (Builders y Semillas Realistas)

Ubicación: `backend/tests/fixtures/`.

### 10.1 Builders en Go
Para escribir pruebas expresivas y legibles, se implementa el patrón **Test Data Builder**:

```go
// backend/tests/fixtures/variant_builder.go
type VariantBuilder struct {
    productType string
    attributes  map[string]any
}

func NewPlankVariant() *VariantBuilder {
    return &VariantBuilder{
        productType: "tablon",
        attributes: map[string]any{
            "especie": "Tornillo",
            "calidad": "Común",
            "espesor": 2.0,
            "ancho":   8.0,
            "largo":   10.0,
        },
    }
}
func (b *VariantBuilder) WithSpecies(s string) *VariantBuilder { b.attributes["especie"] = s; return b }
func (b *VariantBuilder) WithLength(l float64) *VariantBuilder { b.attributes["largo"] = l; return b }
```

### 10.2 Semillas de Prueba (Seeds)
- **Sedes:** Paita (Principal), Chiclayo, Talara.
- **Usuarios:** Dueño (`dueno@madererasjt.pe`), Administrativo Paita, Ventas Talara, Encargado Patio Paita.
- **Productos:**
  - Tablón Tornillo 2" × 8" × 10'
  - Tablón Cedro 1" × 6" × 12'
  - Tablón Hualtaco 3" × 6" × 10'
  - Triplay Fenólico 18 mm 4' × 8'
  - Triplay Lupuna 4 mm 4' × 8'

---

## 11. Pipeline de Integración Continua (CI en GitHub Actions)

Ubicación: `.github/workflows/ci.yml`.

### 11.1 Etapas del Pipeline

```mermaid
flowchart LR
    Lint["1. Lint & Formato<br>(golangci-lint / eslint)"]
    Unit["2. Pruebas Unitarias<br>(Go test / Angular Jest)"]
    Integ["3. Pruebas de Integración<br>(Testcontainers PostgreSQL 16)"]
    E2E["4. E2E Celular<br>(Playwright Headless)"]
    Build["5. Compilación de Artefactos<br>(Go Binary / Angular Prod)"]

    Lint --> Unit
    Unit --> Integ
    Integ --> E2E
    E2E --> Build
```

1. **Lint & Static Analysis (< 1 min):** Ejecuta `golangci-lint` (con chequeo de inyecciones y errores no manejados) y `npm run lint` en frontend.
2. **Pruebas Unitarias (< 1 min):** Ejecuta todas las pruebas de dominio de Go y los componentes de Angular.
3. **Pruebas de Integración (< 2.5 min):** Levanta PostgreSQL en Docker mediante `testcontainers-go`, aplica migraciones completas con `maderera_migrator` y corre las pruebas transaccionales con `maderera_app`.
4. **Pruebas E2E Móviles (< 2 min):** Levanta backend y frontend compilados en CI y corre las 4 pruebas de Playwright en viewport móvil.
5. **Criterio de Bloqueo de Merge:**
   - Si una sola prueba falla, el merge a `main` queda **estrictamente bloqueado**.
   - Cero vulnerabilidades críticas o altas detectadas por `govulncheck` y `npm audit`.
   - **Tiempo total del pipeline:** Máximo 6 minutos y 30 segundos.

---

## 12. Pruebas de Aceptación del Dueño (UAT para la Semana Piloto)

Escenarios de validación manual en patio ejecutados por el personal real durante la semana piloto previa a la puesta en marcha definitiva:

| # | Rol y Sede | Escenario de Prueba en Patio | Pasos en el Celular | Resultado Esperado |
| --- | --- | --- | --- | --- |
| **UAT-1** | **Encargado** (Patio Paita) | Llega camión con 50 tablones de Tornillo 2"x8"x10'. | Entra a "Registrar Ingreso" → Elige Paita → Selecciona variante con 2 toques → Ingresa cantidad 50 → Guarda. | La pantalla no le pide costo en ningún momento. El stock de Paita sube de inmediato en 50 piezas. La línea entra a la bandeja de pendientes. |
| **UAT-2** | **Dueño** (Celular / Laptop) | Completar el costo de la compra del camión. | Abre menú "Costos Pendientes" → Ve el ingreso registrado en UAT-1 → Ingresa S/ 38.50 por pieza → Guarda. | El costo queda guardado permanentemente. La línea desaparece de la bandeja de pendientes. Un intento de volver a editar el costo no está permitido. |
| **UAT-3** | **Ventas** (Tienda Talara) | Venta de mostrador de 4 planchas de triplay fenólico 18mm. | Abre "Registrar Salida" → Elige Motivo "Venta" → Escribe en referencia "Guía 001-492 Sr. Carlos" → Digita 4 planchas → Guarda. | El stock de Talara descuenta 4 planchas. En el comprobante digital no figura ningún costo de compra. |
| **UAT-4** | **Encargado** (Patio Paita) | Despacho de 20 tablones de Cedro hacia Talara. | Abre "Transferencias" → Toca "Nueva Transferencia" → Origen Paita, Destino Talara → Agrega 20 tablones → Toca "Despachar". | Paita descuenta 20 tablones inmediatamente. La transferencia queda en estado "En Tránsito". Talara aún no suma el stock. |
| **UAT-5** | **Ventas** (Tienda Talara) | Recepción de la transferencia con madera golpeada. | Abre "Transferencias Pendientes" → Selecciona el despacho de UAT-4 → Revisa la carga física: cuenta 18 sanos y 2 rajados → Digita "18 recibidos" y motivo de diferencia "2 dañados en transporte" → Confirma. | Talara suma 18 piezas a su stock disponible. La transferencia pasa a "Recibida". El Dueño ve en su panel una alerta con la diferencia de 2 piezas reportadas. |
| **UAT-6** | **Encargado** (Patio Chiclayo) | Intento de salida sin stock con saldo en cero. | Abre "Registrar Salida" → Selecciona tablón sin stock → Intenta guardar salida de 2 piezas. | La app rechaza la operación con el mensaje en rojo: *"Stock insuficiente en Chiclayo. No tienes autorización para registrar salidas sin stock."* |
| **UAT-7** | **Encargado** (Patio Paita) | Corte de 1 tablón largo de 10 pies en dos piezas utilizables. | Abre "Operación Corte" → Selecciona pieza madre (1 tablón de 10') → Ingresa piezas resultantes: 1 de 6' y 1 de 4' → Guarda. | En un solo toque, el stock descuenta 1 pieza de 10' y suma 1 pieza de 6' y 1 pieza de 4'. El historial queda vinculado como corte. |
| **UAT-8** | **Dueño** (Desde su casa) | Vendedor de Talara reporta robo de celular en la noche. | Dueño abre la app → Menú "Usuarios" → Ubica al vendedor → Toca "Cerrar sesión en todos los dispositivos" y activa "Desactivar". | En menos de 1 segundo, la app en el celular robado queda bloqueada y pide login, impidiendo que terceros vean precios, stock o clientes. |

---

## 13. Plan de Implementación por Etapas Actualizado

Cronograma técnico detallado para la ejecución de las fases de desarrollo:

| Fase | Alcance y Entregables | Duración Estimada | Dependencias | Criterio de Salida (DoD) | Valor Entregado en Producción |
| --- | --- | --- | --- | --- | --- |
| **Fase 1** | Cimientos, monorepo, Docker dev, chi, healthcheck, Angular layout base. | **1 a 1.5 semanas** | Fase 0 aprobada | `make up` funcional, healthcheck 200 OK, CI básico en verde. | Entorno de desarrollo estandarizado y pipeline CI listo. |
| **Fase 2** | Identidad, sedes, roles RBAC, JWT rotativo, Argon2id, auditoría inmutable. | **2 semanas** | Fase 1 | Pruebas de alcance por sede y revocación inmediata pasando al 100%. | Sistema de usuarios y sedes seguro. Login mobile-first operativo. |
| **Fase 3** | Catálogo extensible, atributos dinámicos, clave canónica, precios por sede. | **2 semanas** | Fase 2 | Agregar tipo de producto nuevo sin migraciones; cálculo exacto de pie tablar. | Catálogo maestro de tablones y triplay listo para uso. |
| **Fase 4** | Núcleo de inventario: ingresos, salidas, ajustes, kardex, bloqueo FOR UPDATE, costos pendientes. | **2.5 a 3 semanas** | Fase 3 | Pruebas de concurrencia y conciliación en verde. Encargado sin costo operativo. | **Gestión completa de stock y kardex en patios y tiendas**. |
| **Fase 5** | Transferencias entre sedes (despacho/recepción/anulación con FOR UPDATE) y Cortes atómicos. | **2 semanas** | Fase 4 | Pruebas de transferencias cruzadas sin deadlocks; corte atómico verificado. | Movimiento seguro de mercadería entre Paita, Chiclayo y Talara. |
| **Fase 6** | Carga inicial por importación Excel/CSV (2 pasos), alertas de stock mínimo en app. | **1.5 semanas** | Fase 4 | Importación con plantilla real valida y carga inventario inicial de una sede. | **Capacidad de cargar el inventario real de patio**. |
| **Fase 7** | Despliegue en VPS del Dueño con Caddy, migraciones automáticas, backups cifrados age. | **1.5 semanas** | Fases 4 y 6 | Restauración probada en contenedor efímero; UAT superado en semana piloto. | **Sistema en Producción Real**. |
| **Fase 8** | Adaptador de alertas WhatsApp (Opcional post-MVP). | *Post-MVP (2 sem)* | Fase 7 + Aprobación Meta | Mensajes automáticos de stock mínimo al celular del Dueño vía Meta Cloud API. | Notificaciones push directas a WhatsApp. |

### 13.1 Punto de Corte Mínimo para Iniciar Piloto en una Sede (Paita)
Para comenzar a operar en la sede principal de Paita y validar la adopción en patio sin esperar el 100% del software:
- **Hito de Corte:** Conclusión exitosa de la **Fase 4 + Fase 6 (Importación)**.
- **Capacidades Operativas en el Piloto:**
  1. Carga inicial del conteo físico de Paita mediante la plantilla Excel.
  2. Registro cotidiano de ingresos por el Encargado sin ver costos.
  3. Completado único de costos por el Dueño desde su laptop.
  4. Salidas por venta y consumo interno con referencia libre.
  5. Consulta de stock en tiempo real y kardex para auditoría.
- *Las transferencias entre sedes (Fase 5) pueden continuar su desarrollo mientras Paita ya opera su inventario local de forma productiva.*

---

## 14. Ejecución de Pruebas en Entorno Estándar (Sin BypassSandbox)

Para ejecutar la suite de pruebas unitarias y de integración sin requerir permisos elevados ni `BypassSandbox`, el entorno de ejecución debe cumplir con los siguientes requisitos estándar:

### 14.1 Requisitos del Entorno
1. **Binario de Go en PATH del Sandbox:**
   - La herramienta `go` debe estar en el `PATH` estándar del sistema (`/usr/local/go/bin` o `/usr/bin/go`).
   - Si se utiliza una instalación en `/home/linuxbrew/.linuxbrew/bin/go`, debe crearse un enlace simbólico en `/usr/local/bin/go` o incluirse en `/etc/environment` para que las sesiones sin privilegios lo resuelvan automáticamente.
2. **Acceso al Socket de Docker para Testcontainers:**
   - `testcontainers-go` se comunica con el daemon de Docker a través de `/var/run/docker.sock`.
   - El socket `/var/run/docker.sock` debe estar montado en el sandbox o accesible para el usuario del proceso (grupo `docker` asignado), permitiendo la creación de contenedores efímeros de PostgreSQL 16 sin acceso a la red externa.
   - La variable de entorno `TESTCONTAINERS_RYUK_DISABLED=false` (o `true` si el recolector de contenedores Ryuk no es requerido) puede configurarse según las políticas del host.

### 14.2 Comandos de Ejecución

```bash
# 1. Pruebas unitarias de dominio puro (sin I/O, sin Docker, ejecución instantánea):
go test -v ./internal/inventory/domain/... ./internal/catalog/domain/...

# 2. Pruebas de integración completas (con Testcontainers PostgreSQL 16 local):
go test -v ./tests/integration/inventory/...

# 3. Pruebas de concurrencia y detección de data races:
go test -v -race -count=50 ./tests/integration/inventory/ -run "TestInventory_Concurrency_TwoSimultaneousReversals_Barrier"
```

