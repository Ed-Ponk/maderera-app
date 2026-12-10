# 06 — Arquitectura de Seguridad y Control de Acceso

Este documento detalla el modelo integral de seguridad, autenticación, autorización y protección de datos para la Maderera San Judas Tadeo. Define las salvaguardas técnicas implementadas para mitigar riesgos operativos y comerciales, garantizando la inmutabilidad del inventario y la estricta confidencialidad de los costos de compra.

---

## 1. Modelo de Amenazas (Threat Model)

El modelo de amenazas identifica qué activos protegemos, contra quiénes nos defendemos y cuál es la estrategia de mitigación implementada.

```mermaid
flowchart TD
    subgraph Activos ["Activos Críticos"]
        A1["Integridad del Kardex y Stock"]
        A2["Costos de Compra y Márgenes Comerciales"]
        A3["Disponibilidad Operativa en Patio y Sedes"]
        A4["Registro Histórico de Auditoría"]
    end

    subgraph Adversarios ["Perfiles de Adversarios"]
        T1["Usuario Curioso (Ventas / Encargado)"]
        T2["Usuario Desleal con Acceso a Sede"]
        T3["Dispositivo Extraviado o Robado"]
        T4["Atacante Externo en Internet"]
    end

    T1 -->|Intenta leer costos o márgenes| A2
    T2 -->|Intenta alterar stock o encubrir mermas| A1
    T3 -->|Secuestro de sesión activa| A1 & A2
    T4 -->|Fuerza bruta, XSS, CSRF, inyección| A1 & A3

    classDef activo fill:#e8f5e9,stroke:#2e7d32,stroke-width:2px;
    classDef amenaza fill:#ffebee,stroke:#c62828,stroke-width:2px;
    class A1,A2,A3,A4 activo;
    class T1,T2,T3,T4 amenaza;
```

### 1.1 Perfiles de Adversarios y Mitigaciones

| Adversario | Motivación / Vector de Ataque | Impacto Potencial | Mitigación Arquitectural |
| --- | --- | --- | --- |
| **Usuario Curioso** (Empleado interno de Ventas o Encargado) | Inspección de DevTools, respuestas HTTP o llamadas a la API para conocer los costos de compra y márgenes del negocio. | Fuga de información comercial sensible a clientes o competencia. | **Filtrado en serialización:** El campo `unit_cost` jamás viaja en las respuestas JSON (`omitempty` con puntero `nil`) si el rol carece del permiso `ver_costos_compra`. Rutas de costos protegidas con `403`. |
| **Usuario Desleal con acceso a sede** (Encargado o Vendedor) | Intentar alterar movimientos de otra sede, registrar salidas ficticias o borrar movimientos para encubrir faltantes físicos. | Descuadre de saldos, pérdidas económicas, pérdida de trazabilidad. | **Verificación de alcance (`user_warehouses`):** El caso de uso rechaza operaciones fuera de sede con `403 warehouse_out_of_scope`. **Ledger inmutable:** No hay `UPDATE` ni `DELETE`; solo corrección mediante inverso auditado. |
| **Dispositivo Perdido o Robado** | Acceso físico no autorizado a un celular operativo de patio que quedó con sesión abierta. | Manipulación de stock por terceros ajenos a la empresa. | **Tokens duales de vida corta:** Access token vive solo 15 minutos en memoria RAM (sin `localStorage`). Refresh token rotativo en cookie `httpOnly`, revocable de inmediato por el Dueño al reportar el extravío. |
| **Atacante Externo** | Escaneo masivo, fuerza bruta en el login, intentos de inyección SQL, CSRF o secuestro de cookies vía XSS. | Compromiso del servidor, alteración de la base de datos, denegación de servicio. | **Caddy con HTTPS forzado:** Mismo origen (sin CORS cruzado). Rate limiting en login. **Consultas parametrizadas con sqlc** (cero concatenación SQL). Argon2id en contraseñas. |

---

## 2. Autenticación y Ciclo de Vida de Tokens

La aplicación implementa una estrategia de **tokens duales** (Access Token + Refresh Token Rotativo) diseñada para equilibrar seguridad y usabilidad móvil en entornos de baja conectividad.

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuario Móvil
    participant FE as Frontend Angular (Memoria)
    participant Caddy as Caddy Reverse Proxy
    participant API as AuthHandler / UseCases
    participant DB as PostgreSQL

    U->>FE: Ingresa correo y contraseña
    FE->>Caddy: POST /api/v1/auth/login
    Caddy->>API: Proxy pass
    API->>DB: Verifica credenciales con Argon2id
    API->>DB: Genera refresh_token (hash SHA-256) en familia F1
    API-->>Caddy: Set-Cookie: refresh_token (httpOnly, Secure, SameSite=Strict) + Body { access_token }
    Caddy-->>FE: 200 OK
    Note over FE: Access token se guarda solo en memoria (Signal)

    Note over FE,API: TRAS 15 MINUTOS (Access token expira)
    FE->>API: POST /api/v1/auth/refresh (Cookie enviada automáticamente)
    API->>DB: BEGIN TX
    API->>DB: SELECT WHERE token_hash = sha256(cookie) FOR UPDATE
    alt Token válido y no reutilizado
        API->>DB: Invalida token anterior (is_used = true)
        API->>DB: Emite nuevo refresh_token en familia F1
        API->>DB: COMMIT TX
        API-->>FE: Nuevo access_token + Nueva cookie rotada
    else Token YA fue usado (Detección de Reutilización / Robo)
        API->>DB: ALERTA: Revoca TODA la familia F1 inmediatamente
        API->>DB: COMMIT TX
        API-->>FE: 401 Unauthorized (Sesión destruida en todos los dispositivos)
    end
```

### 2.1 Especificación Técnica de los Tokens

| Parámetro | Access Token (JWT) | Refresh Token (Opaco Rotativo) |
| --- | --- | --- |
| **Tipo** | JSON Web Token (RFC 7519) firmado con HMAC-SHA256 (`HS256`). | Cadena criptográfica aleatoria de 32 bytes (256 bits) generada con `crypto/rand` y codificada en Base64URL. |
| **Vida Útil** | **15 minutos**. | **7 días** con ventana deslizante (se renueva con cada uso). |
| **Almacenamiento en Cliente** | **Exclusivamente en memoria RAM** (Signal del `AuthStore`). **Prohibido en `localStorage` o `sessionStorage`**. | Almacenado por el navegador en una cookie: `HttpOnly; Secure; SameSite=Strict; Path=/api/v1/auth`. Inaccesible por JavaScript. |
| **Almacenamiento en Backend** | No se persiste en base de datos; se valida criptográficamente con la clave secreta de firma. | Se persiste **hasheado con SHA-256** en la tabla `refresh_tokens`. Nunca en texto plano. |
| **Contenido (Claims)** | `sub` (user_id), `role`, `warehouses` (array de IDs asignados), `exp`, `iat`, `iss`. | N/A (token opaco). La metadata asociada vive en la base de datos (`family_id`, `user_id`, `expires_at`, `is_used`). |

### 2.2 Detección de Reutilización (Token Reuse Detection)

La rotación de refresh tokens mitiga el riesgo de intercepción. Si un atacante logra clonar un refresh token:
1. El usuario legítimo o el atacante consumirán el token para obtener un nuevo access token.
2. Cuando la otra parte intente utilizar el mismo token (ahora marcado con `is_used = true`), el backend detecta una **anomalía de seguridad crítica**.
3. **Respuesta automática:** El caso de uso revoca inmediatamente **todos los refresh tokens de la misma `family_id`**, invalidando cualquier sesión activa del usuario y forzando reautenticación completa. Se inserta un evento de severidad alta en `audit_log` (`auth.token_reused_alert`).

### 2.3 Revocación Inmediata y Verificación en Middleware

Para resolver el problema clásico de los JWTs (donde un usuario desactivado o con rol modificado sigue operando hasta que expire el token), el backend implementa una **verificación obligatoria en cada petición HTTP autenticada** dentro del middleware:

```mermaid
flowchart TD
    Req["Petición HTTP con Bearer Token"] --> MW["AuthMiddleware"]
    MW -->|1. Valida firma HMAC-SHA256| SigValid{"¿Firma y exp válidos?"}
    SigValid -- No --> E401A["401 unauthenticated"]
    SigValid -- Sí --> DBCheck["2. Consulta indexada a PostgreSQL"]
    
    subgraph DBCheckQuery ["Consulta ultrarrápida (<0.2 ms)"]
        Q["SELECT is_active, role, token_version FROM users WHERE id = $1;\nSELECT warehouse_id FROM user_warehouses WHERE user_id = $1;"]
    end
    
    DBCheck --> DBCheckQuery
    DBCheckQuery --> StateCheck{"¿Usuario activo y token_version coincide?"}
    StateCheck -- No --> E401B["401 unauthenticated (Sesión revocada al instante)"]
    StateCheck -- Sí --> Ctx["Inyecta Actor actualizado en context.Context\n(Rol y sedes frescas en tiempo real)"]
    Ctx --> UC["Caso de Uso"]
```

#### Justificación del Costo en Base de Datos
- **Volumen supuesto:** Menos de 5 usuarios simultáneos y menos de 500 movimientos diarios.
- **Rendimiento:** Es una búsqueda por clave primaria (`PK users.id`) y un barrido de índice sobre `user_warehouses(user_id)`. Toma **~0.1 a 0.2 ms** en local.
- **Comparativa:** Frente a los 30–100 ms de latencia de red móvil 4G, el sobrecosto es de **<0.3%**, pero elimina por completo la ventana de exposición: si el Dueño desactiva a un empleado o le quita una sede, **el cambio rige en 0 ms en la siguiente petición**, sin esperar los 15 minutos del JWT.

#### Acción: "Cerrar sesión en todos los dispositivos"
- **Endpoint propio:** `POST /api/v1/auth/revoke-sessions` (para el usuario autenticado).
- **Endpoint administrativo:** `POST /api/v1/users/{id}/revoke-sessions` (ejecutado por el Dueño).
- **Mecánica:** Incrementa `token_version` en `users` y marca `is_revoked = true` en todos los refresh tokens de la tabla `refresh_tokens`. Cualquier JWT emitido previamente con un `token_version` anterior es rechazado en su siguiente intento.
- **Prueba de integración:** `tests/integration/identity/immediate_revocation_test.go` demuestra que tras invocar la revocación, una petición subsiguiente con el token previo falla inmediatamente con `401`.

### 2.4 Protección contra CSRF y XSS

- **Mitigación XSS:** Al residir el access token únicamente en la memoria de la SPA, ningún script inyectado mediante XSS puede volcar credenciales persistentes desde `localStorage`. Las cookies de refresco tienen la bandera `HttpOnly`, impidiendo su lectura por `document.cookie`.
- **Mitigación CSRF:** Las cookies de refresh poseen la directiva `SameSite=Strict`, lo que impide que el navegador las adjunte en peticiones originadas desde sitios externos. Las peticiones de negocio exigen el header `Authorization: Bearer <access_token>`, el cual no puede ser enviado automáticamente por un formulario HTML cruzado.

### 2.5 Atomicidad de sesión, refresh concurrente y contrato de despliegue

Las operaciones que crean o destruyen sesiones se ejecutan bajo un **Unit of Work** compartido y con bloqueos explícitos sobre la fila del usuario:

- **Login:** `SELECT ... FOR UPDATE` por email dentro de la transacción, verificación Argon2id sobre la fila bloqueada, creación del refresh token, consulta de sedes y auditoría `auth.login_success` en la misma transacción. Los fallos de credenciales se auditan fuera de la transacción y actualizan el limitador de intentos solo después de confirmar el rollback. Esto elimina la ventana en la que un cambio de contraseña concurrente podía dejar una sesión creada con la clave anterior.
- **Cambio de contraseña:** la vigencia de `current_password` se comprueba después de adquirir `SELECT ... FOR UPDATE` sobre `users.id`; por tanto, dos cambios concurrentes con la misma clave inicial no pueden duplicar efectos ni auditorías.
- **Refresh con detección de reutilización:** la detección se basa únicamente en el hash del token y su estado dentro de la transacción. La consulta de sedes (`GetUserWarehousesWithTx`) ocurre en las ramas de gracia y rotación válida, nunca antes de decidir si hubo reutilización. Un fallo auxiliar al leer sedes no enmascara ni retrasa la alerta `auth.token_reused_alert`.

El frontend encadena los interceptores en este orden estricto:

```ts
export const httpInterceptors: HttpInterceptorFn[] = [errorInterceptor, authInterceptor];
```

`authInterceptor` observa el `HttpErrorResponse` original antes de que `errorInterceptor` lo transforme en `ApiError`. Ante un `401` de una petición protegida, comparte un único `refreshInFlight$` entre todos los waiters, reintenta con el nuevo access token y marca el reintento con `SKIP_AUTH_REFRESH` para impedir un segundo ciclo. Un `401` del propio refresh o del reintento revoca la sesión local y notifica a otras pestañas; errores de red o `5xx` se propagan sin cerrar la sesión.

**Compatibilidad de despliegue:** el contrato actual de `200 OK` en login, refresh y cambio de contraseña es `{ access_token, user: { id, email, full_name, role, must_change_password, warehouses } }`. Las versiones anteriores del frontend esperaban campos planos (`user_id`, `warehouse_ids`) y no aceptan este payload; a la inversa, el frontend actual no acepta el payload plano anterior. No se implementó una capa de compatibilidad porque enmascararía errores de contrato y añadiría estado innecesario. La mitigación operativa es desplegar backend y frontend **juntos**, en la misma ventana, y verificar login + refresh inmediatamente después; ante un despliegue parcial, revertir ambos componentes al par de versiones conocido.

---

## 3. Gestión y Políticas de Contraseñas

La fuerza laboral de aserradero y almacén requiere una política de contraseñas robusta pero pragmática, evitando mecanismos que fuercen a anotar contraseñas en papel.

### 3.1 Parámetros de Hashing con Argon2id

Se emplea **Argon2id** (estándar recomendado por OWASP y RFC 9106) con parámetros calibrados para servidores modernos:

```go
// backend/platform/auth/password.go
type Argon2Params struct {
    Memory      uint32 // 64 MB (65536 KiB)
    Iterations  uint32 // 1 pasada
    Parallelism uint8  // 4 hilos concurrentes
    SaltLength  uint32 // 16 bytes generados con crypto/rand
    KeyLength   uint32 // 32 bytes de salida
}
```

- Cada hash generado almacena sus parámetros en formato modular estándar:  
  `$argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>`
- La verificación de contraseña utiliza `subtle.ConstantTimeCompare` para prevenir ataques de temporización (timing attacks).

#### Límite de Concurrencia de Hashing (Protección de Memoria del VPS)
Dado que cada operación de Argon2id consume 64 MB de memoria RAM y 4 núcleos lógicos, un atacante que envíe 20 peticiones concurrentes de login podría intentar inducir una caída por Out-Of-Memory (OOM) en un VPS de 2 GB o 4 GB.  
Para impedirlo, el servicio de hashing en Go (`platform/auth/password.go`) utiliza un **semáforo de concurrencia estricto**:
```go
// Limita las operaciones simultáneas de Argon2id a un máximo de 2 trabajadores
var argon2Semaphore = make(chan struct{}, 2)

func HashPassword(password string) (string, error) {
    argon2Semaphore <- struct{}{}        // Adquiere ticket (bloquea si hay 2 en curso)
    defer func() { <-argon2Semaphore }() // Libera ticket al finalizar
    // Ejecuta Argon2id (Pico máximo de RAM = 2 × 64 MB = 128 MB)
    ...
}
```
Esto garantiza que la memoria dedicada a autenticación jamás supere los 128 MB de RAM, protegiendo la estabilidad del servidor ante ráfagas.

### 3.2 Política Mínima de Contraseñas

- **Longitud mínima:** 12 caracteres.
- **Composición:** Al menos una letra mayúscula, una letra minúscula, un número y un símbolo/signo de puntuación. Validada de forma estricta y única en el backend (`platform/auth/password.go`), reflejada visualmente en el frontend.
- **Sin expiración periódica forzada:** La rotación periódica arbitraria induce contraseñas predecibles (p. ej. `Maderera2026!`). Se exige cambio solo ante sospecha de compromiso o restablecimiento por el Dueño.

### 3.3 Restablecimiento sin Correo Electrónico

Los trabajadores de patio y almacén no cuentan con correo electrónico corporativo. El flujo de restablecimiento es administrado por el Dueño:

```mermaid
sequenceDiagram
    autonumber
    actor E as Empleado (Olvido)
    actor D as Dueño
    participant UI as Panel de Usuarios (Dueño)
    participant API as UserHandler
    participant DB as PostgreSQL

    E->>D: Solicita restablecer su acceso
    D->>UI: Ubica al usuario y toca "Restablecer Contraseña"
    UI->>API: POST /api/v1/users/{id}/reset-password
    API->>DB: Genera clave temporal segura (8 caracteres alfanuméricos)
    API->>DB: Hashea con Argon2id y setea must_change_password = true
    API->>DB: Revoca todos los refresh_tokens del usuario
    API-->>UI: Muestra clave temporal UNA sola vez (ej. "Tad-8492")
    D->>E: Entrega la contraseña temporal en persona o WhatsApp
    E->>API: Login con contraseña temporal
    API-->>E: 200 OK con bandera must_change_password = true
    E->>API: POST /api/v1/auth/change-password (ingresa nueva clave personal)
    API->>DB: TX única: actualiza hash, must_change_password=false, token_version+1, revoca sesiones, crea familia nueva y audita
    API-->>E: 200 OK { access_token, user (must_change_password=false) } + Set-Cookie nuevo refresh_token
```

#### Contrato Atómico de Cambio de Contraseña (`POST /api/v1/auth/change-password`)
Para eliminar sesiones obsoletas sin interrumpir al usuario en su primer ingreso ni permitir reutilización de credenciales anteriores, el endpoint ejecuta una **única transacción PostgreSQL**:
1. Valida la política mínima (`>=12` caracteres, mayúscula, minúscula, número y símbolo) y, dentro de la misma transacción y después de bloquear la fila del usuario con `SELECT ... FOR UPDATE`, verifica la clave actual con Argon2id.
2. Actualiza `password_hash` y establece `must_change_password = false`.
3. Incrementa `token_version` en `users` (invalidando de inmediato todos los access tokens previos de todas las sesiones abiertas).
4. Marca `is_revoked = true` en **todos** los `refresh_tokens` previos del usuario (cerrando sesiones secundarias sin detonar falsos positivos de reutilización).
5. Crea un nuevo `refresh_token` bajo un **`family_id` nuevo** e independiente.
6. Inserta el evento `auth.password_changed` en `audit_log` dentro de la misma transacción (si cualquier paso falla, se ejecuta rollback completo).
7. Responde con el mismo contrato de `POST /api/v1/auth/login`: `{ access_token, user }` (con el `token_version` nuevo y `must_change_password: false`) y cabecera `Set-Cookie: refresh_token` (`HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/api/v1/auth`, `Max-Age=604800`).

### 3.4 Arranque y Recuperación del Dueño

#### Arranque Inicial (Bootstrap)
- Variables: `INITIAL_OWNER_EMAIL` e `INITIAL_OWNER_PASSWORD`.
- Al correr migraciones, si la tabla `users` está vacía, crea al Dueño inicial con la contraseña provista y marca `must_change_password = true`.
- **Invalidación definitiva:** Tras el primer cambio de contraseña realizado por el Dueño, la contraseña inicial definida en variables de entorno **queda invalidada para siempre** en la base de datos (se almacena el nuevo hash de Argon2id) y no se vuelve a leer ni reutilizar, incluso si las variables permanecieran configuradas en el archivo `.env`.

#### Recuperación de Emergencia del Dueño (Comando CLI en Contenedor)
Si el Dueño olvida su contraseña y no tiene otra sesión abierta, se provee un comando administrativo seguro ejecutable únicamente con acceso root o SSH al servidor VPS dentro del contenedor de la API:
```bash
docker compose exec api ./maderera-api --recover-owner "dueno@madererasjt.pe"
```
- **Mecánica:**
  1. Verifica que el usuario exista y tenga el rol `dueño`.
  2. Genera una contraseña temporal segura de 10 caracteres (`crypto/rand`).
  3. Actualiza el hash de Argon2id en `users`, establece `must_change_password = true` e incrementa `token_version` (cerrando cualquier sesión previa).
  4. Inserta un registro en `audit_log` con acción `auth.owner_recovered` y actor `SYSTEM (UUID 00000000-0000-0000-0000-000000000000)`.
  5. Imprime la contraseña temporal en la consola local del servidor para que el Dueño inicie sesión y establezca una nueva.

---

## 4. Autorización: Matriz de Permisos como Código

La autorización en la Maderera San Judas Tadeo combina **Role-Based Access Control (RBAC)** con validación obligatoria de **Alcance por Sede (Warehouse Scope)**.

```mermaid
flowchart LR
    Req["Petición HTTP entrante"] --> AuthM["Middleware: Autenticación"]
    AuthM -->|Extrae JWT claims| Ctx["Context (UserID, Role, Warehouses)"]
    Ctx --> UC["Caso de Uso de Negocio"]
    
    subgraph UseCaseCheck ["Validaciones en el Caso de Uso"]
        P1{"¿Tiene el Permiso de la Acción?"}
        P2{"¿Sede en user_warehouses o es Dueño?"}
        P3{"¿Operación especial? (ej. Salida sin stock)"}
    end

    UC --> P1
    P1 -- No --> E403A["403 Forbidden"]
    P1 -- Sí --> P2
    P2 -- No --> E403B["403 warehouse_out_of_scope"]
    P2 -- Sí --> P3
    P3 -- No permitido --> E403C["403 negative_stock_forbidden"]
    P3 -- Permitido --> Exec["Ejecuta Transacción de Base de Datos"]
```

### 4.1 Matriz de Permisos en Código (`permission.go`)

Ubicación: `backend/internal/identity/domain/permission.go`.

```go
package identitydomain

type Permission string

const (
    PermissionViewStock            Permission = "ver_stock"
    PermissionRegisterEntry        Permission = "registrar_ingresos"
    PermissionRegisterExit         Permission = "registrar_salidas"
    PermissionNegativeStockExit    Permission = "salida_sin_stock"
    PermissionTransferDispatch     Permission = "transferencia_despachar"
    PermissionTransferReceive      Permission = "transferencia_recibir"
    PermissionTransferCancel       Permission = "transferencia_anular"
    PermissionCut                  Permission = "registrar_corte"
    PermissionAdjust               Permission = "registrar_ajuste"
    PermissionViewCosts            Permission = "ver_costos_compra"
    PermissionCompleteCost         Permission = "completar_costos"
    PermissionAdjustCost           Permission = "ajustar_costos"
    PermissionManageCatalog        Permission = "administrar_catalogo"
    PermissionManageWarehouses     Permission = "administrar_sedes"
    PermissionManageUsers          Permission = "administrar_usuarios"
    PermissionImportOpening        Permission = "importar_apertura"
)

var RolePermissions = map[Role][]Permission{
    RoleOwner: {
        PermissionViewStock, PermissionRegisterEntry, PermissionRegisterExit,
        PermissionNegativeStockExit, PermissionTransferDispatch, PermissionTransferReceive,
        PermissionTransferCancel, PermissionCut, PermissionAdjust, PermissionViewCosts,
        PermissionCompleteCost, PermissionAdjustCost, PermissionManageCatalog,
        PermissionManageWarehouses, PermissionManageUsers, PermissionImportOpening,
    },
    RoleAdmin: {
        PermissionViewStock, PermissionRegisterEntry, PermissionRegisterExit,
        PermissionNegativeStockExit, PermissionTransferDispatch, PermissionTransferReceive,
        PermissionTransferCancel, PermissionCut, PermissionAdjust, PermissionViewCosts,
        PermissionCompleteCost, PermissionAdjustCost, PermissionManageCatalog,
        PermissionImportOpening,
    },
    RoleSales: {
        PermissionViewStock, PermissionRegisterExit, PermissionNegativeStockExit,
        PermissionTransferReceive,
    },
    RoleWarehouseKeeper: {
        PermissionViewStock, PermissionRegisterEntry, PermissionRegisterExit,
        PermissionTransferDispatch, PermissionTransferReceive, PermissionTransferCancel,
        PermissionCut, PermissionAdjust,
    },
}
```

### 4.2 Verificación de Alcance por Sede (Scope Check)

Toda operación sobre una sede (salvo para el rol Dueño) exige que el `warehouse_id` del movimiento coincida con una de las sedes registradas en `user_warehouses`:

```go
// backend/internal/warehouses/usecases/validate_scope.go
func (uc *ValidateScopeUseCase) Validate(ctx context.Context, actor Actor, warehouseID uuid.UUID) error {
    if actor.Role == identitydomain.RoleOwner {
        return nil // El Dueño tiene alcance omnisciente
    }
    for _, assignedID := range actor.AssignedWarehouses {
        if assignedID == warehouseID {
            return nil
        }
    }
    return apperrors.New(apperrors.CodeWarehouseOutOfScope, "No tienes acceso a la sede seleccionada.")
}
```

### 4.3 Pruebas Automatizadas de Seguridad

| Prueba | Archivo | Qué valida |
| --- | --- | --- |
| **Prueba de RBAC** | `tests/integration/identity/rbac_test.go` | Verifica que un rol sin el permiso adecuado sea rechazado con `403 Forbidden` en cada endpoint. |
| **Prueba de Alcance de Sede** | `tests/integration/warehouses/scope_test.go` | Comprueba que un Administrativo de Talara reciba `403 warehouse_out_of_scope` si intenta operar en Paita. |
| **Prueba de Confidencialidad de Costos** | `tests/integration/inventory/cost_visibility_test.go` | Invoca `stock`, `kardex`, `transferencias` y `movimientos` con tokens de Ventas y Encargado, validando que el campo `unit_cost` no exista en el JSON de respuesta. Valida además `403` en `/pending-costs`. |

---

## 5. Protección del Endpoint de Login

Para prevenir ataques de fuerza bruta, ataques de denegación de servicio por bloqueo malicioso y enumeración de cuentas:

### 5.1 Extracción Segura de IP y Proxies de Confianza

El backend en Go nunca lee ciegamente la cabecera `X-Forwarded-For`. Un atacante podría falsificarla para eludir controles o inculpar a terceros:
- Se define la variable de entorno `TRUSTED_PROXIES` (por ejemplo: `127.0.0.1/32,172.16.0.0/12` para Caddy y la red interna de Docker).
- El middleware de extracción de IP verifica que la dirección inmediata del socket (`RemoteAddr`) pertenezca a la subred de `TRUSTED_PROXIES`.
- **Solo si proviene del proxy de confianza**, se toma la primera IP no confiable del encabezado `X-Forwarded-For` o el encabezado `X-Real-IP` inyectado por Caddy. Si la petición llega de cualquier otra fuente, se utiliza exclusivamente `RemoteAddr`.

### 5.2 Limitación Progresiva por (Email + IP) en lugar de Bloqueo Duro

Un bloqueo duro por email (ej. "a los 5 intentos se bloquea la cuenta `dueno@madererasjt.pe`") crearía un vector trivial de **Denegación de Servicio (DoS)**: un atacante externo podría bloquear permanentemente al Dueño y a los administrativos simplemente enviando peticiones fallidas continuas.

Para evitarlo, se implementa una **espera progresiva (progressive delay / exponential backoff)** vinculada estrictamente al par `(email, client_ip)`:

```mermaid
flowchart TD
    Login["Petición POST /api/v1/auth/login"] --> CheckProxy["Extrae IP validando TRUSTED_PROXIES"]
    CheckProxy --> Key["Clave de Rate Limit: email + client_ip"]
    Key --> AttCount{"¿Intentos fallidos recientes?"}
    
    AttCount -- "0 a 2 fallos" --> Allow["Retardo 0s -> Evalúa credenciales"]
    AttCount -- "3 fallos" --> D2["Retardo forzado 2s -> Evalúa credenciales"]
    AttCount -- "4 fallos" --> D4["Retardo forzado 4s -> Evalúa credenciales"]
    AttCount -- "5 fallos" --> D8["Retardo forzado 8s -> Evalúa credenciales"]
    AttCount -- "6+ fallos" --> DMax["Retardo exponencial (hasta 60s) o 429 Too Many Requests"]
```

- **Aislamiento por IP:** Si un atacante desde una IP `203.0.113.50` intenta adivinar la clave de `dueno@madererasjt.pe`, solo el atacante sufre las esperas exponenciales o el bloqueo `429`. El Dueño legítimo conectándose desde su IP residencial o móvil habitual puede iniciar sesión de inmediato y sin fricción.
- **Ventana de deslizamiento:** Tras un inicio de sesión exitoso desde esa IP, el contador de fallos para esa tupla se restablece inmediatamente a cero.
- **Prueba automatizada de aislamiento:** `tests/integration/identity/login_rate_limiting_test.go` demuestra que 10 intentos fallidos para un usuario desde una IP simulada A no afectan la capacidad de login ni aumentan la latencia de peticiones legítimas del mismo u otro usuario desde la IP simulada B.

### 5.3 Respuestas Uniformes Anti-Enumeración
Tanto si el usuario no existe como si la contraseña es incorrecta, la respuesta HTTP es idéntica en código, mensaje y tiempo de ejecución:

```json
{
  "error": {
    "code": "unauthenticated",
    "message": "Credenciales incorrectas. Verifica tu correo y contraseña.",
    "request_id": "req-auth-fail-01"
  }
}
```
*(Para evitar ataques de temporización, si el usuario no existe en la base de datos, el backend ejecuta un hash dummy de Argon2id antes de responder).*

---

## 6. Auditoría Inmutable (`audit_log`)

Toda operación relevante queda asentada en una bitácora transaccional append-only para trazabilidad forense.

### 6.1 Eventos Sujetos a Auditoría

- **Autenticación:** `auth.login_success`, `auth.login_failed`, `auth.token_reused_alert`, `auth.password_changed`, `auth.password_reset`.
- **Inventario:** `movement.created`, `movement.reversed`, `movement_line.cost_completed`, `movement_line.cost_adjusted`.
- **Transferencias:** `transfer.dispatched`, `transfer.received`, `transfer.cancelled`.
- **Alertas y Configuración:** `warehouse.allow_negative_changed`, `alert.opened`, `alert.resolved`, `user.created`, `user.deactivated`.

### 6.2 Protección Estricta contra Modificaciones
La tabla `audit_log` es **estrictamente append-only**:
- En los privilegios de PostgreSQL, el usuario de la aplicación (`maderera_app`) solo posee permisos `INSERT` y `SELECT` sobre `audit_log`.
- Los comandos `UPDATE`, `DELETE` y `TRUNCATE` están revocados a nivel de motor de base de datos (`REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM maderera_app;`).
- Si un atacante lograra inyección de código a nivel de aplicación, la base de datos abortará cualquier intento de alterar el historial.

### 6.3 Separación de Roles en PostgreSQL (Migrador vs. Aplicación)

Para garantizar el principio de mínimo privilegio en el motor de base de datos, se configuran dos roles de PostgreSQL estrictamente aislados:

1. **`maderera_migrator` (Rol Propietario / DDL):**
   - Utilizado **únicamente** por el contenedor de un solo uso de migraciones (`migrate`) antes de que levante la API.
   - La contraseña y cadena de conexión de este rol **NO existen en las variables de entorno de la API** (`maderera_api`), garantizando aislamiento estricto de credenciales.
   - Posee privilegios de creación y modificación de esquema (`CREATE TABLE`, `ALTER TABLE`, `DROP`, `CREATE INDEX`).
   - Es el `OWNER` de todas las tablas, secuencias y vistas del esquema.
   - Tras ejecutar las migraciones, otorga permisos específicos al rol de aplicación.

2. **`maderera_app` (Rol de Ejecución en Tiempo Real / DML Mínimo):**
   - Utilizado por la API de Go durante su funcionamiento habitual (`DATABASE_URL`).
   - **Cero privilegios DDL:** No puede crear, alterar ni eliminar tablas o columnas.
   - Privilegios DML estándar (`SELECT`, `INSERT`, `UPDATE`, `DELETE`) en tablas transaccionales de dominio (`movements`, `movement_lines`, `users`, `stock_balances`, etc.).
   - **Sobre `audit_log`:** Únicamente `INSERT` y `SELECT`. Cualquier intento de `UPDATE` o `DELETE` falla con error nativo de PostgreSQL (`permission denied for table audit_log`).

```sql
-- deploy/postgres/init-roles.sql (Script de inicialización)
CREATE ROLE maderera_migrator WITH LOGIN PASSWORD '${DB_MIGRATOR_PASSWORD}';
CREATE ROLE maderera_app WITH LOGIN PASSWORD '${DB_APP_PASSWORD}';

-- Propietario de la base de datos y esquema
GRANT ALL PRIVILEGES ON DATABASE maderera_db TO maderera_migrator;
\connect maderera_db
GRANT ALL ON SCHEMA public TO maderera_migrator;

-- Permisos otorgados por el migrador a la aplicación
GRANT CONNECT ON DATABASE maderera_db TO maderera_app;
GRANT USAGE ON SCHEMA public TO maderera_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO maderera_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO maderera_app;

-- Revocación explícita sobre auditoría
REVOKE UPDATE, DELETE, TRUNCATE ON audit_log FROM maderera_app;
```

#### Paridad de Roles en Pruebas con Testcontainers
Los tests de integración del backend (`tests/integration/setup_test.go`) con `testcontainers-go` ejecutan este mismo esquema de dos roles:
- El contenedor de PostgreSQL arranca y corre las migraciones con `maderera_migrator`.
- La suite de pruebas instancia la API y ejecuta todas las peticiones HTTP conectándose como `maderera_app`.
- Esto garantiza en el pipeline de CI que si algún caso de uso intentara ejecutar una operación no permitida (o modificar `audit_log`), la prueba fallará de inmediato.

### 6.4 Consulta de Auditoría y Retención
- **Consulta:** El Dueño dispone de un visor cronológico con filtros por sede, usuario, rango de fechas y tipo de entidad (`GET /api/v1/audit`).
- **Retención:** Se mantienen 2 años de eventos en la tabla activa. Pasado ese lapso, un script de mantenimiento puede archivar particiones en almacenamiento frío comprimido.

---

## 7. Seguridad en Transporte y Cabeceras (Caddy)

El servidor web **Caddy** gestiona los certificados TLS y aplica una arquitectura de **Mismo Origen (Same-Origin)**, eliminando la necesidad de CORS permisivos.

```mermaid
flowchart LR
    Client["Navegador Móvil / App"] -->|HTTPS TLS 1.3 / madererasjt.pe| Caddy["Caddy Reverse Proxy"]
    Caddy -->|/ -> Static files| SPA["Angular Standalone SPA"]
    Caddy -->|/api/* -> http://localhost:8080| GoAPI["Go REST API (Puerto 8080)"]
```

### 7.1 Configuración de Cabeceras en Caddyfile

```caddyfile
# deploy/Caddyfile
madererasjt.pe {
    encode gzip zstd

    # Cabeceras de seguridad estrictas
    header {
        Strict-Transport-Security "max-age=31536000; includeSubDomains; preload"
        X-Content-Type-Options "nosniff"
        X-Frame-Options "DENY"
        Referrer-Policy "strict-origin-when-cross-origin"
        Content-Security-Policy "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none';"
        Permissions-Policy "geolocation=(), camera=(), microphone=(), payment=()"
        -Server
    }

    # API Backend
    handle /api/* {
        reverse_proxy localhost:8080 {
            header_up X-Real-IP {remote_host}
            header_up X-Forwarded-For {remote_host}
            header_up X-Forwarded-Proto {scheme}
        }
    }

    # SPA Frontend
    handle {
        root * /var/www/maderera/browser
        try_files {path} /index.html
        file_server
    }
}
```

### 7.2 Compatibilidad de Content-Security-Policy (CSP) con Angular en Producción

La política de seguridad de contenido (`Content-Security-Policy`) configurada en Caddy ha sido verificada contra el comportamiento del compilador de Angular en producción (`ng build --configuration production`):
- **Scripts (`script-src 'self'`):** Angular genera bundles con hash de contenido en sus nombres (`main.[hash].js`, `polyfills.[hash].js`) y los referencia vía `<script src="...">`. No se utiliza `eval()` ni código JavaScript incrustado en etiquetas `<script>`, cumpliendo estrictamente con `'self'` sin requerir `'unsafe-eval'` ni `'unsafe-inline'`.
- **Estilos (`style-src 'self' 'unsafe-inline'`):** Angular compila componentes con encapsulamiento de vistas emulado (`ViewEncapsulation.Emulated`) e inyecta fragmentos de estilos críticos en línea en el `<head>` del HTML. Por ello, la política permite `'unsafe-inline'` para estilos. Se prohíbe cargar hojas de estilo desde orígenes externos.
- **Protección contra Clickjacking (`frame-ancestors 'none'` y `X-Frame-Options DENY`):** Impide terminantemente que la aplicación sea embebida dentro de un `<iframe>` en sitios web maliciosos para robar toques o engañar al usuario.
- **Aislamiento de Conexiones (`connect-src 'self'`):** Garantiza que la SPA solo pueda enviar peticiones AJAX/Fetch a su propio dominio (`/api/*`), bloqueando cualquier intento de exfiltración de datos a servidores externos.

---

## 8. Seguridad de Datos, Secretos y Respaldos

1. **Inyección SQL Imposible:** El 100% de las sentencias SQL se compilan con `sqlc` usando `pgx/v5`. Se ejecutan exclusivamente mediante sentencias preparadas parametrizadas (`$1, $2`). Queda terminantemente prohibido construir consultas concatenando strings.
2. **Gestión de Secretos:** Claves secretas de JWT, contraseñas de base de datos y llaves de cifrado se suministran por variables de entorno inyectadas en tiempo de ejecución por Docker Compose. El repositorio ignora activamente `.env` y archivos `.key`.
3. **Ofuscación de Logs (`slog`):** El formateador estructurado de logs sanitiza automáticamente los campos sensibles:
   - `password`, `token`, `refresh_token`, `authorization` se sustituyen por `[REDACTED]`.
   - Si ocurre un error de base de datos (500), el detalle técnico de PostgreSQL va al log del servidor; al cliente solo se le entrega `request_id` y mensaje genérico.
4. **Respaldos Cifrados Asimétricos y Gestión de Claves:**
   - **Cifrado Asimétrico con `age`:** El contenedor de backup en el VPS cifra los volcados de base de datos (`pg_dump`) utilizando una clave pública (`age1...`).
   - **Principio de Aislamiento de Claves:** La clave privada (`AGE-SECRET-KEY-1...`) **NUNCA reside en el VPS**, ni en variables de entorno, ni en archivos del sistema de archivos del servidor. Si el VPS fuera comprometido físicamente o mediante un exploit web, el atacante no podrá descifrar los respaldos históricos ni los que se generen a partir de ese momento.
   - **Custodia de la Clave Privada por el Dueño:**
     1. Guardada en el gestor de contraseñas personal y seguro del Dueño (ej. 1Password o Bitwarden con autenticación multifactor).
     2. Almacenada en una memoria USB cifrada guardada en la caja fuerte física de la oficina principal de la maderera.
   - **Procedimiento de Verificación y Restauración con la Clave:**
     La prueba de restauración nunca se ejecuta descifrando en el VPS de producción directamente con la clave privada persistida en disco. Se realiza:
     1. En una máquina administrativa segura fuera del VPS o en un contenedor efímero de prueba:
        ```bash
        # Descifra el volcado utilizando la clave privada suministrada solo durante la operación
        age --decrypt -i owner_age_private.key db_20261114_030000.dump.age > db_restore.dump
        
        # Restaura en la base de datos de destino
        pg_restore --clean --if-exists -h localhost -p 5432 -U maderera_migrator -d maderera_db db_restore.dump
        ```
     2. Se documenta una prueba mensual obligatoria de restauración en entorno de laboratorio para validar que el archivo resultante no esté corrupto y que la suma de filas coincida.

---

## 9. Escaneo de Vulnerabilidades en CI/CD

El pipeline de integración continua (`.github/workflows/ci.yml`) audita el código y sus dependencias antes de cada fusión a `main`:

```yaml
# Fragmento de .github/workflows/ci.yml
security-audit:
  runs-on: ubuntu-latest
  steps:
    - uses: actions/checkout@v4

    - name: Set up Go
      uses: actions/setup-go@v5
      with:
        go-version: '1.26.11'

    - name: Escaneo de vulnerabilidades en Go
      run: |
        go install golang.org/x/vuln/cmd/govulncheck@latest
        cd backend && govulncheck ./...

    - name: Set up Node.js
      uses: actions/setup-node@v4
      with:
        node-version: '20'

    - name: Auditoría de dependencias npm
      run: |
        cd frontend && npm audit --audit-level=high
```

---

## 10. Lista de Riesgos Aceptados para el MVP

Para mantener el sistema enfocado, simple y desplegable en los tiempos del MVP, se aceptan conscientemente los siguientes riesgos:

| # | Riesgo Aceptado | Justificación Operativa | Salvaguarda Compensatoria |
| --- | --- | --- | --- |
| 1 | **Sin Autenticación de Dos Factores (2FA/MFA) por SMS o TOTP** | El personal de almacén en patio no dispone de teléfonos inteligentes con apps autenticadoras ni cobertura móvil constante para SMS. | IP Rate Limiting estricto con espera progresiva en login, revocación inmediata en cada petición (<0.2ms en PostgreSQL) y contraseñas robustas con Argon2id. |
| 2 | **Sin integración con Identity Providers corporativos (SSO / OAuth2)** | La empresa no utiliza Active Directory ni Google Workspace para empleados de patio. | Directorio local de identidades con Argon2id gestionado centralmente por el Dueño. |
| 3 | **Sin WAF en la nube (Cloudflare / AWS WAF)** | Se prioriza evitar costos de infraestructura externa y mantener un stack autónomo en VPS con Caddy. | Caddy gestiona rate limiting, mitigación de ataques web estándar y filtrado estricto de cabeceras. |
| 4 | **Base de Datos Única en el VPS (Sin Replicación Multi-Región en Tiempo Real)** | Para mantener la arquitectura en un único VPS económico de bajo costo operativo sin sobrecargar la administración de infraestructura en la fase inicial. | Respaldos diarios automáticos con `pg_dump`, cifrado asimétrico con `age`, copia externa fuera del VPS y procedimiento de recuperación probado con RPO de 24 horas y RTO < 1 hora. |
| 5 | **Uso de `'unsafe-inline'` en `style-src` (CSP)** | Angular compila componentes con encapsulamiento de vistas emulado e inyecta estilos críticos en línea en el `<head>` del documento HTML. | `script-src 'self'` prohíbe terminantemente scripts en línea o eval. La directiva prohíbe orígenes externos para estilos. Se registra como mejora futura la adopción de nonces criptográficos dinámicos para eliminar `'unsafe-inline'`. |
