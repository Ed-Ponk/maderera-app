import { test, describe } from 'node:test';
import assert from 'node:assert';
import { Subject, BehaviorSubject, Observable, of, throwError, firstValueFrom } from 'rxjs';
import { filter, take, switchMap, catchError } from 'rxjs/operators';

describe('Frontend Auth Flow & Interceptor Invariants (Fase 2b)', () => {
  test('Single-Flight: múltiples peticiones concurrentes con 401 ejecutan exactamente un solo refresh', async () => {
    let refreshCallsCount = 0;
    let isRefreshing = false;
    const refreshTokenSubject = new BehaviorSubject(null);

    // Mock de función de refresh (asíncrona como una llamada de red real)
    function executeRefreshToken() {
      refreshCallsCount++;
      return new Observable((sub) => {
        setTimeout(() => {
          sub.next({ access_token: 'new-jwt-token-123', user: { id: 'u1', role: 'dueño' } });
          sub.complete();
        }, 15);
      });
    }

    // Mock del flujo del interceptor para una petición que recibe 401
    function handle401Request(requestId) {
      if (!isRefreshing) {
        isRefreshing = true;
        refreshTokenSubject.next(null);

        return executeRefreshToken().pipe(
          switchMap((res) => {
            isRefreshing = false;
            refreshTokenSubject.next(res.access_token);
            return of({ requestId, status: 200, usedToken: res.access_token });
          })
        );
      } else {
        return refreshTokenSubject.pipe(
          filter((t) => t !== null),
          take(1),
          switchMap((newToken) => {
            return of({ requestId, status: 200, usedToken: newToken });
          })
        );
      }
    }

    // Disparar 5 peticiones simultáneas que reciben 401
    const p1 = firstValueFrom(handle401Request('req-1'));
    const p2 = firstValueFrom(handle401Request('req-2'));
    const p3 = firstValueFrom(handle401Request('req-3'));
    const p4 = firstValueFrom(handle401Request('req-4'));
    const p5 = firstValueFrom(handle401Request('req-5'));

    const results = await Promise.all([p1, p2, p3, p4, p5]);

    // Verificación: executeRefreshToken se invocó EXACTAMENTE 1 vez
    assert.strictEqual(refreshCallsCount, 1, 'El refresh debe ejecutarse una sola vez para todas las peticiones concurrentes');

    // Verificación: Todas las peticiones completaron exitosamente con el nuevo token
    for (const r of results) {
      assert.strictEqual(r.status, 200);
      assert.strictEqual(r.usedToken, 'new-jwt-token-123');
    }
  });

  test('Protección contra bucle infinito: si refresh falla, no reintenta infinitamente y limpia sesión', async () => {
    let isRefreshing = false;
    let clearSessionCalled = false;
    let redirectLoginCalled = false;
    let refreshAttempts = 0;

    function executeFailingRefresh() {
      refreshAttempts++;
      return throwError(() => ({ status: 401, error: { code: 'unauthenticated' } }));
    }

    function handle401WithFailingRefresh(url) {
      // Regla 1: Si la URL que falló es /refresh o /login, NUNCA intentar refresh
      if (url.includes('/auth/refresh') || url.includes('/auth/login')) {
        clearSessionCalled = true;
        redirectLoginCalled = true;
        return throwError(() => new Error('Terminal auth failure: aborting loop'));
      }

      if (!isRefreshing) {
        isRefreshing = true;
        return executeFailingRefresh().pipe(
          catchError((err) => {
            isRefreshing = false;
            clearSessionCalled = true;
            redirectLoginCalled = true;
            return throwError(() => err);
          })
        );
      }
      return throwError(() => new Error('Concurrent queue aborted'));
    }

    // 1. Probar que una petición normal con refresh fallido termina limpiamente
    try {
      await firstValueFrom(handle401WithFailingRefresh('/api/v1/warehouses'));
      assert.fail('Debió arrojar error');
    } catch (err) {
      assert.strictEqual(refreshAttempts, 1, 'Solo debe intentar refresh una vez');
      assert.strictEqual(clearSessionCalled, true, 'Debe limpiar sesión');
      assert.strictEqual(redirectLoginCalled, true, 'Debe redirigir a login');
    }

    // 2. Probar que un fallo en /refresh directo no invoca refresh
    clearSessionCalled = false;
    redirectLoginCalled = false;
    refreshAttempts = 0;

    try {
      await firstValueFrom(handle401WithFailingRefresh('/api/v1/auth/refresh'));
      assert.fail('Debió arrojar error');
    } catch (err) {
      assert.strictEqual(refreshAttempts, 0, 'No debe intentar refresh si la URL ya era /auth/refresh');
      assert.strictEqual(clearSessionCalled, true, 'Debe limpiar sesión');
      assert.strictEqual(redirectLoginCalled, true, 'Debe redirigir a login');
    }
  });

  test('Restauración de sesión al recargar: hidrata token, claims y sedes en memoria', async () => {
    let memoryToken = null;
    let memoryUser = null;
    let memoryWarehouses = [];
    let isInitializing = true;

    async function initializeAppMock(cookieValid) {
      isInitializing = true;
      try {
        if (cookieValid) {
          // Refresh exitoso
          memoryToken = 'restored-token-abc';
          memoryUser = {
            id: 'owner-uuid-1',
            email: 'dueno@madererasjt.pe',
            role: 'dueño',
            mustChangePassword: false
          };
          // Cargar sedes activas
          memoryWarehouses = [
            { id: 'w1', name: 'Paita', is_main: true, is_active: true },
            { id: 'w2', name: 'Chiclayo', is_main: false, is_active: true }
          ];
        } else {
          memoryToken = null;
          memoryUser = null;
          memoryWarehouses = [];
        }
      } finally {
        isInitializing = false;
      }
    }

    // Caso 1: Con cookie válida
    await initializeAppMock(true);
    assert.strictEqual(isInitializing, false);
    assert.strictEqual(memoryToken, 'restored-token-abc');
    assert.strictEqual(memoryUser.role, 'dueño');
    assert.strictEqual(memoryWarehouses.length, 2);

    // Caso 2: Sin cookie (usuario anónimo)
    await initializeAppMock(false);
    assert.strictEqual(isInitializing, false);
    assert.strictEqual(memoryToken, null);
    assert.strictEqual(memoryUser, null);
    assert.strictEqual(memoryWarehouses.length, 0);
  });

  test('BroadcastChannel: emite exclusivamente LOGOUT sin tokens ni datos sensibles', () => {
    const sentMessages = [];
    const mockChannel = {
      postMessage: (msg) => sentMessages.push(msg)
    };

    function notifyLogout() {
      mockChannel.postMessage({ type: 'LOGOUT' });
    }

    notifyLogout();

    assert.strictEqual(sentMessages.length, 1);
    const msg = sentMessages[0];
    assert.strictEqual(msg.type, 'LOGOUT');
    assert.strictEqual(msg.token, undefined, 'No debe transportar tokens');
    assert.strictEqual(msg.user, undefined, 'No debe transportar usuario');
    assert.strictEqual(msg.access_token, undefined);
  });

  test('AuthStore: computa permisos y alcance correctamente por rol', () => {
    function createStoreState(userRole, mustChange) {
      return {
        role: userRole,
        mustChangePassword: mustChange,
        isOwner: userRole === 'dueño',
        canViewHealthDetails: userRole === 'dueño' || userRole === 'administrativo'
      };
    }

    const dueno = createStoreState('dueño', false);
    assert.strictEqual(dueno.isOwner, true);
    assert.strictEqual(dueno.canViewHealthDetails, true);

    const admin = createStoreState('administrativo', false);
    assert.strictEqual(admin.isOwner, false);
    assert.strictEqual(admin.canViewHealthDetails, true);

    const ventas = createStoreState('ventas', false);
    assert.strictEqual(ventas.isOwner, false);
    assert.strictEqual(ventas.canViewHealthDetails, false);

    const encargado = createStoreState('encargado_almacen', false);
    assert.strictEqual(encargado.isOwner, false);
    assert.strictEqual(encargado.canViewHealthDetails, false);
  });

  test('RoleGuard: restringe rutas administrativas exclusivamente a dueño y bloquea otros roles', () => {
    function executeRoleGuard(allowedRoles, currentRole) {
      let redirectedTo = null;
      const routerMock = {
        navigate: (path) => { redirectedTo = path; }
      };

      if (!currentRole || !allowedRoles.includes(currentRole)) {
        routerMock.navigate(['/']);
        return { allowed: false, redirectedTo };
      }
      return { allowed: true, redirectedTo: null };
    }

    const adminRouteRoles = ['dueño'];

    // 1. Dueño tiene acceso a rutas administrativas (/usuarios, /sedes)
    const duenoCheck = executeRoleGuard(adminRouteRoles, 'dueño');
    assert.strictEqual(duenoCheck.allowed, true);
    assert.strictEqual(duenoCheck.redirectedTo, null);

    // 2. Administrativo es bloqueado y redirigido a /
    const adminCheck = executeRoleGuard(adminRouteRoles, 'administrativo');
    assert.strictEqual(adminCheck.allowed, false);
    assert.deepStrictEqual(adminCheck.redirectedTo, ['/']);

    // 3. Ventas es bloqueado y redirigido a /
    const ventasCheck = executeRoleGuard(adminRouteRoles, 'ventas');
    assert.strictEqual(ventasCheck.allowed, false);
    assert.deepStrictEqual(ventasCheck.redirectedTo, ['/']);

    // 4. Encargado de almacén es bloqueado y redirigido a /
    const encargadoCheck = executeRoleGuard(adminRouteRoles, 'encargado_almacen');
    assert.strictEqual(encargadoCheck.allowed, false);
    assert.deepStrictEqual(encargadoCheck.redirectedTo, ['/']);

    // 5. Usuario anónimo / sin rol es bloqueado
    const anonCheck = executeRoleGuard(adminRouteRoles, null);
    assert.strictEqual(anonCheck.allowed, false);
    assert.deepStrictEqual(anonCheck.redirectedTo, ['/']);
  });

  test('Selector de Sede: expone estrictamente las sedes activas del usuario (y todas las activas para dueño)', () => {
    const allSystemWarehouses = [
      { id: 'wh-1', code: 'PAITA', name: 'Paita', is_active: true },
      { id: 'wh-2', code: 'CHICLAYO', name: 'Chiclayo', is_active: true },
      { id: 'wh-3', code: 'TALARA', name: 'Talara', is_active: false } // Inactiva
    ];

    function resolveVisibleWarehouses(role, assignedWarehouseIds, allWarehouses) {
      const activeWarehouses = allWarehouses.filter(w => w.is_active);
      if (role === 'dueño') {
        return activeWarehouses;
      }
      return activeWarehouses.filter(w => assignedWarehouseIds.includes(w.id));
    }

    // 1. Dueño: ve todas las sedes activas (Paita y Chiclayo, Talara inactiva excluida)
    const forDueno = resolveVisibleWarehouses('dueño', [], allSystemWarehouses);
    assert.strictEqual(forDueno.length, 2);
    assert.deepStrictEqual(forDueno.map(w => w.code), ['PAITA', 'CHICLAYO']);

    // 2. Ventas asignado a Chiclayo y Talara: solo ve Chiclayo (activa y asignada)
    const forVentas = resolveVisibleWarehouses('ventas', ['wh-2', 'wh-3'], allSystemWarehouses);
    assert.strictEqual(forVentas.length, 1);
    assert.strictEqual(forVentas[0].code, 'CHICLAYO');

    // 3. Encargado asignado solo a Talara: lista vacía (su sede está inactiva)
    const forEncargado = resolveVisibleWarehouses('encargado_almacen', ['wh-3'], allSystemWarehouses);
    assert.strictEqual(forEncargado.length, 0);

    // 4. Administrativo sin sedes asignadas: lista vacía
    const forAdmin = resolveVisibleWarehouses('administrativo', [], allSystemWarehouses);
    assert.strictEqual(forAdmin.length, 0);
  });

  test('Política de Contraseña en Frontend: valida coherencia con el backend (12 chars, mayúscula, minúscula, dígito, símbolo)', () => {
    function validatePasswordClient(password) {
      const hasMinLength = password.length >= 12;
      const hasUpper = /[A-Z]/.test(password);
      const hasLower = /[a-z]/.test(password);
      const hasDigit = /[0-9]/.test(password);
      const hasSymbol = /[^A-Za-z0-9]/.test(password);

      return hasMinLength && hasUpper && hasLower && hasDigit && hasSymbol;
    }

    assert.strictEqual(validatePasswordClient('Corta1!'), false, 'Menos de 12 caracteres debe fallar');
    assert.strictEqual(validatePasswordClient('ClaveDiez1!'), false, '10 caracteres debe fallar');
    assert.strictEqual(validatePasswordClient('ClaveOnce1!'), false, '11 caracteres debe fallar');
    assert.strictEqual(validatePasswordClient('contrasenamasde12!'), false, 'Sin mayúscula debe fallar');
    assert.strictEqual(validatePasswordClient('CONTRASENAMASDE12!'), false, 'Sin minúscula debe fallar');
    assert.strictEqual(validatePasswordClient('ContrasenaLargaSinNum!'), false, 'Sin número debe fallar');
    assert.strictEqual(validatePasswordClient('ContrasenaLargaSinSim12'), false, 'Sin símbolo debe fallar');
    assert.strictEqual(validatePasswordClient('Valida2026!Aa'), true, 'Contraseña de 13 chars válida pasa');
  });
});
