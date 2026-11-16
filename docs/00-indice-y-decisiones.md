# Documento 00: Índice Maestro, Glosario, Registro de Decisiones y Auditoría de Consistencia

**Proyecto:** Sistema de Control de Inventario y Trazabilidad — Maderera San Judas Tadeo  
**Versión:** 1.0.0  
**Fecha:** Noviembre 2026  
**Estado:** Cierre Formal de la Fase 0 (Diseño Técnico Completo)

---

## 1. Índice General de Documentos de la Fase 0

Toda la arquitectura, modelos de datos, flujos de operación, seguridad y despliegue del sistema se encuentran especificados en los siguientes documentos normativos:

| Documento | Título y Enlace | Propósito y Contenido Principal | Estado |
| --- | --- | --- | --- |
| **01** | [01-analisis-y-arquitectura.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/01-analisis-y-arquitectura.md) | Visión global, stack tecnológico, monolito modular, módulos de backend y frontend. | **Aprobado** |
| **02** | [02-modelo-dominio.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/02-modelo-dominio.md) y [02-erd.mmd](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/02-erd.mmd) | Modelo relacional detallado en PostgreSQL, tablas, columnas, constraints, CHECK, índices parciales y diagrama Mermaid ERD. | **Aprobado** |
| **03** | [03-estrategia-inventario.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/03-estrategia-inventario.md) | Unidades de medida, pie tablar, m³, perfiles de catálogo, ledger inmutable, estrategia de bloqueos FOR UPDATE, stock negativo controlado e idempotencia. | **Aprobado** |
| **04** | [04-estructura-carpetas.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/04-estructura-carpetas.md) | Árbol completo del monorepo (`backend`, `frontend`, `deploy`, `scripts`, `tests`), capas de arquitectura hexagonal y contratos de interfaces. | **Aprobado** |
| **05** | [05-flujos.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/05-flujos.md) | Secuencias paso a paso en celular (toques, pantallas, DTOs JSON, transacciones y errores en español) para los 6 flujos de negocio fundamentales. | **Aprobado** |
| **06** | [06-seguridad.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/06-seguridad.md) | Modelo de amenazas, autenticación JWT rotativo, Argon2id con semáforo, revocación inmediata en BD, matriz RBAC en código, auditoría inmutable y roles de BD. | **Aprobado** |
| **07** | [07-despliegue.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/07-despliegue.md) | Compose de producción con servicio de migraciones `migrate` aislado, dimensionamiento paramétrico por RAM (1GB, 2GB, 4GB), Caddyfile, backups cifrados age, UFW y manual del dueño. | **Aprobado** |
| **08** | [08-plan-pruebas.md](file:///home/ponkward/work/san_judas_tadeo/maderera-app/docs/08-plan-pruebas.md) | Pirámide de pruebas, matriz de trazabilidad exhaustiva, pruebas de concurrencia no intermitentes, matemática exacta, E2E con Playwright móvil, CI y UAT de patio. | **Aprobado** |

---

## 2. Glosario en el Vocabulario de la Maderera

Términos del negocio utilizados en el patio, almacén y oficinas de la Maderera San Judas Tadeo, y su correspondencia técnica en el software:

- **Pie tablar (pt):** Unidad de medida de volumen comercial utilizada en el comercio de madera aserrada en el Perú. Equivale al volumen de una tabla imaginaria de 1 pulgada de espesor por 12 pulgadas de ancho por 1 pie de largo ($144\text{ pulg}^3$). Fórmula canónica:  
  $$\text{Pie Tablar} = \frac{\text{Espesor (pulgadas)} \times \text{Ancho (pulgadas)} \times \text{Largo (pies)}}{12}$$
- **Metro cúbico ($\text{m}^3$):** Unidad métrica estándar internacional de volumen. En la maderera se deriva a partir del pie tablar mediante la constante técnica exacta de conversión:  
  $$\text{Volumen en }\text{m}^3 = \frac{\text{Total Pies Tablares}}{423.776}$$
- **Medida nominal:** Dimensiones comerciales con las que se clasifica y comercializa la madera aserrada (espesor y ancho en pulgadas, largo en pies), previas a procesos de contracción por secado o cepillado.
- **Tablón:** Pieza individual de madera aserrada de sección rectangular gruesa (espesor típicamente de 1.5", 2", 3" o más). Su stock se controla en **piezas enteras**; su volumen y metrado se calculan dinámicamente.
- **Triplay:** Tablero contrachapado de madera compuesto por láminas encoladas a presión. Su unidad física de control es la **plancha** (medida comercial típica: 4 pies de ancho por 8 pies de largo, con espesores nominales en milímetros: 4mm, 6mm, 12mm, 15mm, 18mm). No se mide en pies tablares.
- **Retazo:** Pieza corta de madera generada a partir de un corte o sobrante utilizable de un tablón largo. En el sistema no es un "desecho", sino una variante comercial con longitud reducida (ej. 4 pies o 6 pies).
- **Corte:** Operación atómica de taller en patio que descuenta una pieza madre (ej. 1 tablón de 10 pies) e ingresa simultáneamente dos o más piezas hijas de menor longitud (ej. una de 6 pies y otra de 4 pies), registrando merma si hubiera pérdida por sierra o defecto.
- **Merma:** Pérdida física de material maderero producida por desaserrado, cepillado, pudrición, polilla o daño mecánico durante el flete.
- **Kardex:** Registro cronológico, inmutable y auditable de todos los ingresos, salidas, transferencias y ajustes de una variante específica en una sede determinada, reflejando el saldo resultante tras cada movimiento.
- **Sede:** Local físico de operación de la empresa con inventario independiente. Posee un código canónico único en mayúsculas (entre 3 y 20 caracteres alfanuméricos o guion bajo, validado por backend con `^[A-Z0-9_]{3,20}$`). Sedes iniciales del negocio:
  - *PAITA (Paita):* Sede principal, patio central de recepción de camiones y distribución mayorista.
  - *CHICLAYO (Chiclayo):* Tienda y almacén comercial.
  - *TALARA (Talara):* Tienda de venta directa y patio de despacho.
- **Costo pendiente:** Estado transitorio de una línea de inventario registrada por un *Encargado de almacén* durante un ingreso físico en patio, donde `unit_cost IS NULL` debido a que el encargado no tiene acceso a las facturas de compra. Dueño y Administrativo tienen la facultad de completarlo una única vez.
- **Apertura sin costo:** Estado de líneas de inventario cargadas durante la importación inicial de apertura donde no se disponía del costo de compra histórico (`unit_cost IS NULL`). Se gestiona en una bandeja separada de los ingresos cotidianos para no mezclar la operación diaria con la carga histórica.
- **Despacho de transferencia:** Acción de salida de mercadería en la sede origen que descuenta de inmediato el saldo local disponible y coloca la madera en estado `en tránsito`.
- **Recepción de transferencia:** Acción de entrada y verificación física en la sede destino donde el personal local (incluyendo personal de Ventas) cuenta las piezas recibidas, suma al stock disponible y asienta diferencias por faltante o piezas dañadas en viaje.
- **Stock negativo controlado:** Funcionalidad configurable por sede que permite a roles autorizados (*Dueño*, *Administrativo*, *Ventas*) registrar una salida comercial urgente aun cuando el sistema marque saldo cero o insuficiente, dejando una marca transitoria de "sin stock" y notificando al Dueño para su regularización física.
- **Clave de idempotencia:** Identificador único UUID enviado desde el teléfono celular del operario que garantiza que un "doble toque" por lentitud de la red móvil no duplique un ingreso, salida o transferencia en la base de datos.

---

## 3. Registro de Decisiones Arquitectónicas y de Negocio (ADR Log)

A continuación se consolidan las 13 Decisiones Arquitectónicas formales (ADR) acordadas y formalizadas durante la Fase 0:

```mermaid
timeline
    title Cronología de Decisiones de Arquitectura (Fase 0)
    14 Nov 2026 : ADR-01 Monolito Modular en Go y Angular
                 : ADR-02 Medidas Nominales y Fórmulas Exactas
                 : ADR-03 Catálogo Extensible JSONB
                 : ADR-04 Ledger Inmutable de Inventario
                 : ADR-05 Gestión de Costos y Rol Encargado (Opción C)
                 : ADR-06 Bloqueo Ordenado Canónico Anti-Deadlock
                 : ADR-07 Transferencias en 3 Estados y Lock FOR UPDATE
                 : ADR-08 Stock Negativo Controlado y Permiso Propio
                 : ADR-09 JWT Rotativo y Revocación Inmediata en BD
                 : ADR-10 Separación de Roles en PostgreSQL (Migrator/App)
                 : ADR-11 Backups Cifrados Asimétricos con age
                 : ADR-12 Monitoreo Externo Heartbeat (Healthchecks.io)
                 : ADR-13 Despliegue en VPS del Dueño con Parámetros por RAM
```

### ADR-01: Arquitectura de Monolito Modular en Go con Frontend Angular Standalone
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Implementar un backend en Go utilizando una arquitectura de monolito modular con capas bien definidas (Handlers, Casos de Uso, Repositorios, Dominio) acoplado a un frontend SPA en Angular con componentes Standalone y Signals.
- **Motivo:** Evitar la complejidad operativa, costos de infraestructura y latencias de microservicios para un negocio de 1 a 5 usuarios concurrentes, garantizando al mismo tiempo fronteras de código limpias y mantenibilidad a largo plazo.
- **Alternativas descartadas:** Microservicios en contenedores dispersos; backend monolítico tradicional sin separación modular.

### ADR-02: Manejo de Medidas Nominales y Derivación de Volumen sin Columnas Redundantes
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Espesor y ancho se almacenan nominalmente en pulgadas; largo en pies. El pie tablar y los metros cúbicos ($m^3$) se derivan siempre en memoria mediante la constante $423.776$ con precisión `numeric(12,4)`. Queda terminantemente prohibido almacenar columnas de volumen calculadas en la base de datos.
- **Motivo:** Garantizar una única fuente de verdad matemática (Single Source of Truth), erradicando inconsistencias por redondeo acumulativo o desincronización de datos.

### ADR-03: Catálogo Extensible mediante Tipos de Producto y Atributos Dinámicos
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Administrar el catálogo con `product_types`, `attribute_definitions` y una columna `attribute_values` JSONB en `variants`, indexada con GIN y protegida por una `canonical_key` única.
- **Motivo:** Permitir la incorporación futura de nuevos tipos de madera o productos (listones, molduras, machihembrados) mediante simples inserciones en base de datos, sin necesidad de alterar esquemas relacionales ni recompilar el frontend.

### ADR-04: Ledger Transaccional Inmutable y Corrección por Movimiento Inverso
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Las líneas y documentos de movimiento son estrictamente inmutables en cantidades, sedes, variantes y motivos. No existe el comando `DELETE` ni `UPDATE` de cantidades. Cualquier error físico o administrativo se subsana exclusivamente mediante un movimiento inverso de reversión.
- **Motivo:** Asegurar trazabilidad forense absoluta y auditoría matemática inalterable en el kardex.

### ADR-05: Gestión de Costos y Rol Encargado (Opción C con Control)
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** 
  1. `unit_cost` es obligatorio en ingresos registrados por Dueño y Administrativo.
  2. Cuando el Encargado registra un ingreso en patio, no digita ni visualiza costos; la línea queda con `unit_cost IS NULL` (costo pendiente).
  3. Dueño y Administrativo completan el costo pendiente una única vez desde `NULL`. Las correcciones posteriores se efectúan como ajustes de costo append-only y auditados.
  4. La API omite estrictamente el campo `unit_cost` en todas las respuestas a usuarios con roles Ventas o Encargado.
- **Motivo:** Blindar la confidencialidad de los costos de compra frente al personal de patio y venta, sin entorpecer el flujo físico de descarga de madera.

### ADR-06: Bloqueo Ordenado Canónico por Variante y Sede (`SELECT ... FOR UPDATE`)
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Toda mutación de existencias adquiere un bloqueo pesimista ordenando las filas a bloquear siempre en el orden estricto `(variant_id ASC, warehouse_id ASC)`.
- **Motivo:** Erradicar de raíz cualquier riesgo de interbloqueos (*deadlocks*) en la base de datos durante operaciones concurrentes intensivas (como transferencias cruzadas simultáneas entre Paita y Talara).

### ADR-07: Transferencias entre Sedes en 3 Estados Canónicos y Bloqueo Pesimista
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Las transferencias solo admiten los estados `despachada`, `recibida` y `anulada`. Las diferencias en recepción (faltante o daño) se asientan en las columnas por línea (`quantity_received`, `discrepancy_reason`) sin crear estados complejos. Las transiciones de estado bloquean la cabecera con `SELECT ... FOR UPDATE`. Una transferencia recibida no se anula jamás.
- **Motivo:** Representar fielmente la realidad física del transporte en carretera y resolver limpiamente colisiones de concurrencia entre recepción y anulación simultánea.

### ADR-08: Stock Negativo Controlado y Permiso Específico `salida_sin_stock`
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** El stock negativo es configurable por sede (desactivado por defecto). Se crea el permiso explícito `salida_sin_stock`, otorgado a Dueño, Administrativo y Ventas, y **terminantemente prohibido al Encargado de almacén**. Exige observación obligatoria y encola una alerta para regularización.
- **Motivo:** Permitir la venta urgente en tienda cuando el despacho físico precede al ingreso en el sistema, impidiendo abusos no autorizados en el patio de almacén.

### ADR-09: Autenticación con JWT Rotativo y Revocación Inmediata en Base de Datos
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Tokens JWT de acceso de corta duración (15 min) combinados con refresh tokens rotativos con detección de reutilización. El middleware de autenticación valida en cada petición contra PostgreSQL (<0.2 ms) que el usuario siga activo y conserve sus roles y sedes vigentes. Se provee acción para cerrar sesión globalmente en todos los dispositivos.
- **Motivo:** Responder de forma instantánea (0 ms) ante el robo o pérdida del teléfono celular de un empleado en patio o la desvinculación de personal desleal.

### ADR-10: Separación de Privilegios de PostgreSQL: Rol Migrador vs. Rol Aplicación
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Se configuran dos roles de PostgreSQL:
  1. `maderera_migrator`: Propietario del esquema, utilizado exclusivamente por el contenedor de un solo uso `migrate` antes de que levante la API.
  2. `maderera_app`: Utilizado por la API en tiempo de ejecución, con cero privilegios DDL y permisos DML mínimos (en `audit_log` solo posee `INSERT` y `SELECT`).
  Las credenciales del migrador no existen en el entorno de la API.
- **Motivo:** Principio de menor privilegio estricto; si el software de la API sufriera una vulnerabilidad, el atacante no podrá alterar el esquema ni borrar la bitácora de auditoría.

### ADR-11: Cifrado Asimétrico de Respaldos con `age` y Custodia Fuera de Línea
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Los volcados diarios de PostgreSQL se cifran en el VPS utilizando únicamente la **clave pública** de `age`. La **clave privada nunca reside en el servidor VPS**; permanece exclusivamente bajo custodia del Dueño en su gestor de contraseñas y en una memoria USB en caja fuerte.
- **Motivo:** Garantizar que ante un compromiso total del servidor en la nube, el atacante no pueda descifrar la información histórica comercial ni los clientes de la maderera.

### ADR-12: Monitoreo Externo Tipo Heartbeat (Dead Man's Snitch)
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Utilizar un monitor externo independiente (Healthchecks.io y BetterUptime) que recibe pings HTTP periódicos desde la API y el contenedor de backup. Si el ping diario no llega, el servicio externo envía un correo electrónico de alerta inmediata al Dueño y Administrador.
- **Motivo:** Un servidor no puede avisar sobre su propia muerte física o corte de red. Se descarta el envío de alertas directas vía WhatsApp/Telegram desde el servidor por depender de la salud de la misma máquina caída.

### ADR-13: Despliegue Paramétrico en VPS Previamente Contratado por el Dueño
- **Fecha:** 14 de Noviembre de 2026.
- **Decisión:** Aprovechar la infraestructura de VPS Linux ya contratada por el Dueño. Se dimensionan los límites de Docker, el semáforo de Argon2id (1 o 2 trabajadores) y la configuración de PostgreSQL paramétricamente para 1 GB, 2 GB y 4 GB de RAM. Proveedores externos (como Hetzner o DigitalOcean) se documentan como alternativas futuras con precios sujetos a verificación al contratar.
- **Motivo:** Respetar la inversión existente de la empresa y asegurar estabilidad operativa libre de caídas por Out-Of-Memory (OOM).

---

## 4. Supuestos Operativos y Técnicos del Negocio

1. **Escala Operativa:**
   - 3 sedes geográficas (Paita, Chiclayo y Talara).
   - Entre 1 y 5 usuarios concurrentes activos.
   - Hasta 5,000 variantes activas por sede.
   - Carga transaccional promedio de ~500 movimientos diarios.
2. **Entorno de Red y Dispositivos:**
   - Operación principal mediante celulares Android en patio con conectividad móvil (3G/4G).
   - Servidor VPS con latencia de red hacia Piura y Talara inferior a 120 ms.
3. **Límites de Dominio:**
   - Moneda oficial PEN (soles peruanos) referencial.
   - Facturación electrónica (SUNAT) y contabilidad formal quedan expresamente **fuera del alcance** del sistema en el MVP (las ventas solo registran referencia de texto libre).
4. **Resiliencia de Datos:**
   - RPO (Pérdida de datos máxima tolerada ante catástrofe): 24 horas.
   - RTO (Tiempo de recuperación del servicio): Menor a 45 minutos.

---

## 5. Registro de Decisiones Diferidas y Pendientes

| # | Decisión / Pendiente | Responsable | Plazo de Resolución | Opciones Analizadas | Recomendación Técnica |
| --- | --- | --- | --- | --- | --- |
| **5** | Trámite con Meta para WhatsApp Business API | **Dueño** | Durante Fase 2 o Fase 3 (para tenerlo listo en Fase 8) | Trámite directo con Meta Cloud API vs. Proveedor BSP intermedio. | Iniciar trámite directo con Meta para reducir costos mensuales recurrentes. |
| **6** | Destino Secundario Externo para Respaldos en Nube | **Dueño / Tech Lead** | Antes de desplegar la Fase 7 | Cloudflare R2 (S3 compatible) vs. Google Drive corporativo. | **Cloudflare R2** para la sincronización diaria desatendida ($0 de costo en capa gratuita) y copia semanal en Drive. |
| **7** | Relevamiento de Ficha Técnica del VPS Contratado y Dominio | **Dueño** | Previo al inicio de Fase 7 | Relevar RAM, CPU, disco y SSH del VPS actual; registrar `madererasjt.pe` en NIC.pe. | Obtener accesos SSH del VPS actual; registrar dominio nacional `.pe` en NIC.pe. |
| **8** | Provisión de Textos y Archivos Actuales de Patio para Plantilla de Importación | **Dueño** | Previo al inicio de Fase 6 | Formato Excel estándar provisto en la app vs. transcripción manual asistida. | Adaptar los apuntes actuales de cuaderno y Excel de Paita a la plantilla oficial de la app. |
| **10**| Definición de Nuevos Tipos de Producto Post-MVP | **Dueño** | Fase 8 (Opcional) | Listones, Vigas laminadas, Molduras machihembradas. | Validar la extensibilidad del catálogo en Fase 3 asegurando que solo requiera inserción de datos maestros. |

---

## 6. Auditoría de Consistencia Cruzada de la Fase 0

Durante el proceso de diseño y elaboración de los 8 documentos normativos, se identificaron y subsanaron activamente las siguientes **10 discrepancias e inconsistencias técnicas**:

```mermaid
flowchart TD
    subgraph Auditoria ["Hallazgos de Consistencia Cruzada Resueltos"]
        D1["1. Reversibilidad de Transferencias Recibidas"] --> F1["Corregido: Prohibición estricta de anular transferencias recibidas; corrección por ajuste"]
        D2["2. Exposición de Costos a Personal de Patio"] --> F2["Corregido: Opción C implementada; unit_cost filtrado en DTOs para Ventas y Encargado"]
        D3["3. Costo Obligatorio en Carga de Apertura"] --> F3["Corregido: Apertura permite unit_cost NULL gestionada en 'Apertura sin costo'"]
        D4["4. Permiso Ambiguo de Stock Negativo"] --> F4["Corregido: Creado permiso propio salida_sin_stock prohibido para el Encargado"]
        D5["5. Tipos de Producto Fijos en Código ('Viga')"] --> F5["Corregido: Chips dinámicos desde product_types; eliminado término fijo 'Viga'"]
        D6["6. Revocación Pasiva de Tokens (15 min)"] --> F6["Corregido: Revocación inmediata en BD en cada petición (<0.2ms) y botón de cierre global"]
        D7["7. Credenciales Compartidas de BD en la API"] --> F7["Corregido: Servicio one-off 'migrate' con maderera_migrator; API solo con maderera_app"]
        D8["8. Alertas Internas de Caída de Servidor"] --> F8["Corregido: Monitor Heartbeat externo (Healthchecks.io); un VPS no puede avisar de su propia muerte"]
        D9["9. Proveedor de VPS Predeterminado"] --> F9["Corregido: Se relevó que el Dueño ya tiene VPS; Hetzner tratado como alternativa futura"]
        D10["10. CSP Incompatible con Angular"] --> F10["Corregido: script-src 'self' estricto y style-src 'unsafe-inline' registrado como riesgo aceptado"]
    end
```

### Detalle de las Contradicciones Encontradas y Corregidas:

1. **Reversibilidad de Transferencias Recibidas:**
   - *Inconsistencia:* En borradores iniciales se contemplaba la opción de revertir o anular transferencias que ya estuvieran en estado `recibida`.
   - *Corrección:* Se alineó la regla física del negocio: una transferencia `recibida` ya mezcló la madera en el patio destino y no puede anularse. Cualquier error posterior se subsana mediante un ajuste de inventario auditado.
2. **Confidencialidad de Costos frente a Ventas y Encargado:**
   - *Inconsistencia:* En versiones tempranas no estaba claro si el Encargado debía inventar un costo referencial o si Ventas podía ver costos en el kardex.
   - *Corrección:* Se adoptó formalmente la **Opción C**: el Encargado registra ingresos sin costo (`unit_cost IS NULL`), Dueño y Administrativo lo completan una sola vez desde la bandeja de pendientes, y la API filtra y elimina activamente `unit_cost` en todas las consultas para Ventas y Encargado.
3. **Costo de Compra en la Carga Inicial de Apertura:**
   - *Inconsistencia:* Se asumía que la plantilla de importación debía exigir obligatoriamente el costo de compra para cada variante.
   - *Corrección:* Dado que gran parte del inventario acumulado en patio no tiene facturas históricas disponibles, se definió `unit_cost` como opcional en la apertura. Si queda `NULL`, pasa a una vista especial "Apertura sin costo" para completarse cuando el Dueño lo determine.
4. **Control y Permiso de Salida sin Stock:**
   - *Inconsistencia:* Inicialmente se asumía que cualquier usuario que pudiera registrar salidas podía forzar un saldo negativo si la sede lo permitía.
   - *Corrección:* Se definió el permiso explícito `salida_sin_stock` en la matriz RBAC. Este permiso está habilitado para Dueño, Administrativo y Ventas, y **terminantemente denegado al Encargado de almacén**.
5. **Tipos de Producto Cableados en Frontend:**
   - *Inconsistencia:* En ejemplos de búsqueda figuraba la categoría "Viga" como si estuviera fija en el código fuente.
   - *Corrección:* Se limpiaron todas las referencias y se formalizó que los chips de filtrado en la SPA se consultan dinámicamente de la tabla `product_types` (sembrada inicialmente con Tablón y Triplay).
6. **Ventana de Exposición de Tokens Revocados:**
   - *Inconsistencia:* Se aceptaba un riesgo de hasta 15 minutos de latencia para revocar el acceso a un teléfono celular extraviado.
   - *Corrección:* Se implementó la verificación de estado activo y versión de token en el middleware contra PostgreSQL en cada petición (<0.2 ms), logrando **revocación inmediata (0 ms)** y añadiendo la acción de "Cerrar sesión en todos los dispositivos".
7. **Principio de Menor Privilegio en Migraciones de Base de Datos:**
   - *Inconsistencia:* La API recibía las credenciales del superusuario o del propietario de la base de datos para correr migraciones al arrancar.
   - *Corrección:* Se desacopló la migración en un contenedor efímero independiente `migrate` que corre con `maderera_migrator`. El contenedor `api` solo conoce `maderera_app` y no tiene permisos DDL ni capacidad de alterar `audit_log`.
8. **Monitoreo de Infraestructura y Alertas Críticas:**
   - *Inconsistencia:* Se proponía que el servidor VPS enviara mensajes de Telegram o WhatsApp avisando si se caía.
   - *Corrección:* Se identificó que si el VPS pierde red o se apaga, no puede ejecutar scripts. Se adoptó un monitor externo tipo **Heartbeat** (Healthchecks.io) que espera un ping diario tras el backup y supervisa el endpoint `/api/v1/health` desde afuera, notificando por correo electrónico.
9. **Supuesto de Adquisición de Hosting:**
   - *Inconsistencia:* El documento 07 recomendaba Hetzner Cloud como una decisión que debía ejecutarse inmediatamente.
   - *Corrección:* Se aclaró que el Dueño ya cuenta con un VPS contratado. Se ajustaron las directivas de Compose y PostgreSQL para dimensionarse paramétricamente a 1 GB, 2 GB o 4 GB de RAM, tratando a Hetzner y DigitalOcean únicamente como alternativas de migración futura.
10. **Compatibilidad de Content-Security-Policy con Angular:**
    - *Inconsistencia:* Inicialmente se intentó declarar un CSP restrictivo sin `'unsafe-inline'` para estilos, lo que rompía la inyección de estilos críticos en el `<head>` del HTML compilado de Angular.
    - *Corrección:* Se ajustó la directiva a `style-src 'self' 'unsafe-inline'` manteniendo `script-src 'self'` estricto (sin scripts en línea ni eval), registrando la política de estilos como un riesgo aceptado compensado para el MVP.

---

## 7. Dictamen de Cierre de la Fase 0

Con la entrega de los documentos **01 al 08**, el diagrama **02-erd.mmd** y este **Documento Maestro 00**, la **Fase 0: Diseño Técnico (Sin Código)** queda formalmente **concluida y auditada al 100%**.

> [!IMPORTANT]
> **Bloqueo Normativo:**  
> De acuerdo con las reglas de trabajo del proyecto, **no se escribirá ninguna línea de código de aplicación ni se avanzará a la Fase 1 (Cimientos y Entorno)** hasta que el Dueño del proyecto revise y otorgue su aprobación explícita sobre este compendio.
