import '@angular/compiler';
import { test, describe } from 'node:test';
import assert from 'node:assert';
import { Injector, runInInjectionContext, NgZone } from '@angular/core';
import { Router, ActivatedRouteSnapshot } from '@angular/router';
import { HttpRequest, HttpErrorResponse } from '@angular/common/http';
import { of, throwError, Observable, firstValueFrom } from 'rxjs';
import { AuthStore } from '../../src/app/core/state/auth.store';
import { roleGuard } from '../../src/app/core/guards/role.guard';
import { authGuard } from '../../src/app/core/guards/auth.guard';
import { AuthBroadcastService } from '../../src/app/core/services/auth.broadcast';
import { authInterceptor } from '../../src/app/core/interceptors/auth.interceptor';
import { AuthService } from '../../src/app/core/services/auth.service';

describe('Pruebas Frontend sobre Código Real (AuthStore, Guards y Broadcast)', () => {
  describe('AuthStore (código real importado)', () => {
    test('inicializa con estado vacío y computados en false', () => {
      const store = new AuthStore();
      assert.strictEqual(store.isAuthenticated(), false);
      assert.strictEqual(store.role(), null);
      assert.strictEqual(store.isOwner(), false);
      assert.strictEqual(store.canViewHealthDetails(), false);
    });

    test('setSession actualiza estado en memoria y computados de rol dueño', () => {
      const store = new AuthStore();
      store.setSession('test-jwt-token', {
        id: 'u1',
        email: 'dueno@madererasjt.pe',
        fullName: 'Dueño SJT',
        role: 'dueño',
        mustChangePassword: false
      });

      assert.strictEqual(store.isAuthenticated(), true);
      assert.strictEqual(store.accessToken(), 'test-jwt-token');
      assert.strictEqual(store.role(), 'dueño');
      assert.strictEqual(store.isOwner(), true);
      assert.strictEqual(store.canViewHealthDetails(), true);
    });

    test('setSession con rol administrativo tiene canViewHealthDetails en true y isOwner en false', () => {
      const store = new AuthStore();
      store.setSession('test-token-admin', {
        id: 'u2',
        email: 'admin@madererasjt.pe',
        fullName: 'Administrativo SJT',
        role: 'administrativo',
        mustChangePassword: false
      });

      assert.strictEqual(store.isAuthenticated(), true);
      assert.strictEqual(store.isOwner(), false);
      assert.strictEqual(store.canViewHealthDetails(), true);
    });

    test('setSession con rol ventas no tiene acceso a salud detallada ni es dueño', () => {
      const store = new AuthStore();
      store.setSession('test-token-ventas', {
        id: 'u3',
        email: 'ventas@madererasjt.pe',
        fullName: 'Vendedor',
        role: 'ventas',
        mustChangePassword: false
      });

      assert.strictEqual(store.isAuthenticated(), true);
      assert.strictEqual(store.isOwner(), false);
      assert.strictEqual(store.canViewHealthDetails(), false);
    });

    test('clearSession limpia accessToken, user y sedes en memoria', () => {
      const store = new AuthStore();
      store.setSession('test-jwt', {
        id: 'u1',
        email: 'd@sjt.pe',
        fullName: 'Dueño',
        role: 'dueño',
        mustChangePassword: false
      });
      assert.strictEqual(store.isAuthenticated(), true);

      store.clearSession();
      assert.strictEqual(store.isAuthenticated(), false);
      assert.strictEqual(store.accessToken(), null);
      assert.strictEqual(store.user(), null);
    });
  });

  describe('roleGuard (código real importado)', () => {
    test('permite acceso si el rol del store coincide con los permitidos', () => {
      const store = new AuthStore();
      store.setSession('jwt', { id: '1', email: 'd@sjt.pe', fullName: 'Dueño', role: 'dueño', mustChangePassword: false });

      let navigatedPath: any = null;
      const routerMock = { navigate: (path: any) => { navigatedPath = path; } };

      const injector = Injector.create({
        providers: [
          { provide: AuthStore, useValue: store },
          { provide: Router, useValue: routerMock }
        ]
      });

      const route = { data: { roles: ['dueño'] } } as unknown as ActivatedRouteSnapshot;

      const result = runInInjectionContext(injector, () => roleGuard(route, null as any));
      assert.strictEqual(result, true);
      assert.strictEqual(navigatedPath, null);
    });

    test('bloquea y redirige a / si el rol no tiene permiso', () => {
      const store = new AuthStore();
      store.setSession('jwt', { id: '2', email: 'v@sjt.pe', fullName: 'Ventas', role: 'ventas', mustChangePassword: false });

      let navigatedPath: any = null;
      const routerMock = { navigate: (path: any) => { navigatedPath = path; } };

      const injector = Injector.create({
        providers: [
          { provide: AuthStore, useValue: store },
          { provide: Router, useValue: routerMock }
        ]
      });

      const route = { data: { roles: ['dueño'] } } as unknown as ActivatedRouteSnapshot;

      const result = runInInjectionContext(injector, () => roleGuard(route, null as any));
      assert.strictEqual(result, false);
      assert.deepStrictEqual(navigatedPath, ['/']);
    });
  });

  describe('authGuard (código real importado)', () => {
    test('permite acceso si hay usuario autenticado', () => {
      const store = new AuthStore();
      store.setSession('jwt', { id: '1', email: 'd@sjt.pe', fullName: 'Dueño', role: 'dueño', mustChangePassword: false });

      let navigatedPath: any = null;
      const routerMock = { navigate: (path: any) => { navigatedPath = path; } };

      const injector = Injector.create({
        providers: [
          { provide: AuthStore, useValue: store },
          { provide: Router, useValue: routerMock }
        ]
      });

      const result = runInInjectionContext(injector, () => authGuard(null as any, null as any));
      assert.strictEqual(result, true);
      assert.strictEqual(navigatedPath, null);
    });

    test('bloquea y redirige a /login si no hay usuario autenticado', () => {
      const store = new AuthStore();
      store.setInitializing(false); // Finalizada inicialización
      let navigatedPath: any = null;
      const routerMock = { navigate: (path: any) => { navigatedPath = path; } };

      const injector = Injector.create({
        providers: [
          { provide: AuthStore, useValue: store },
          { provide: Router, useValue: routerMock }
        ]
      });

      const result = runInInjectionContext(injector, () => authGuard(null as any, null as any));
      assert.strictEqual(result, false);
      assert.deepStrictEqual(navigatedPath, ['/login']);
    });
  });

  describe('AuthBroadcastService (código real importado)', () => {
    test('emite exclusivamente LOGOUT sin transportar tokens ni datos de usuario', () => {
      const sentMessages: any[] = [];
      const mockChannel = {
        postMessage: (msg: any) => sentMessages.push(msg),
        close: () => {}
      };

      const injector = Injector.create({
        providers: [
          { provide: NgZone, useValue: { run: (fn: Function) => fn() } }
        ]
      });

      const broadcastService = runInInjectionContext(injector, () => new AuthBroadcastService());
      (broadcastService as any).channel = mockChannel;

      broadcastService.notifyLogout();

      assert.strictEqual(sentMessages.length, 1);
      assert.strictEqual(sentMessages[0].type, 'LOGOUT');
      assert.strictEqual(sentMessages[0].token, undefined);
      assert.strictEqual(sentMessages[0].user, undefined);
      assert.strictEqual(sentMessages[0].access_token, undefined);
    });

    test('emite SESSION_REVOKED sin transportar tokens ni datos sensibles', () => {
      const sentMessages: any[] = [];
      const mockChannel = {
        postMessage: (msg: any) => sentMessages.push(msg),
        close: () => {}
      };

      const injector = Injector.create({
        providers: [
          { provide: NgZone, useValue: { run: (fn: Function) => fn() } }
        ]
      });

      const broadcastService = runInInjectionContext(injector, () => new AuthBroadcastService());
      (broadcastService as any).channel = mockChannel;

      broadcastService.notifySessionRevoked();

      assert.strictEqual(sentMessages.length, 1);
      assert.strictEqual(sentMessages[0].type, 'SESSION_REVOKED');
      assert.strictEqual(sentMessages[0].token, undefined);
    });
  });

  describe('authInterceptor (código real importado)', () => {
    test('adjunta Authorization Bearer y X-Warehouse-Id si existen en el store', (_t, done) => {
      const store = new AuthStore();
      store.setSession('real-jwt-token-xyz', { id: 'u1', email: 'd@sjt.pe', fullName: 'Dueño', role: 'dueño', mustChangePassword: false });
      store.setActiveWarehouse({ id: 'wh-paita-uuid', code: 'PAITA', name: 'Paita', address: '', is_main: true, is_active: true } as any);

      const injector = Injector.create({
        providers: [
          { provide: AuthStore, useValue: store },
          { provide: AuthService, useValue: {} },
          { provide: AuthBroadcastService, useValue: {} },
          { provide: Router, useValue: { navigate: () => {} } }
        ]
      });

      const originalReq = new HttpRequest('GET', '/api/v1/health');
      const nextHandler = (req: HttpRequest<any>) => {
        assert.strictEqual(req.headers.get('Authorization'), 'Bearer real-jwt-token-xyz');
        assert.strictEqual(req.headers.get('X-Warehouse-Id'), 'wh-paita-uuid');
        done();
        return of({} as any);
      };

      runInInjectionContext(injector, () => authInterceptor(originalReq, nextHandler).subscribe());
    });

    test('no reintenta si el 401 proviene de /api/v1/auth/refresh (protección bucle)', (_t, done) => {
      let refreshCallsCount = 0;
      let clearSessionCalled = false;
      let navigatedToLogin = false;

      const store = {
        accessToken: () => null,
        activeWarehouse: () => null,
        clearSession: () => { clearSessionCalled = true; }
      };

      const authServiceMock = {
        refreshToken: () => {
          refreshCallsCount++;
          return of({ access_token: 'new-token' });
        }
      };

      const routerMock = {
        navigate: (path: any) => {
          if (path[0] === '/login') navigatedToLogin = true;
        }
      };

      const injector = Injector.create({
        providers: [
          { provide: AuthStore, useValue: store },
          { provide: AuthService, useValue: authServiceMock },
          { provide: AuthBroadcastService, useValue: {} },
          { provide: Router, useValue: routerMock }
        ]
      });

      const refreshReq = new HttpRequest('POST', '/api/v1/auth/refresh');
      const nextHandler = () => throwError(() => new HttpErrorResponse({ status: 401, statusText: 'Unauthorized' }));

      runInInjectionContext(injector, () => {
        authInterceptor(refreshReq, nextHandler).subscribe({
          error: () => {
            assert.strictEqual(refreshCallsCount, 0, 'No debe intentar refrescar si /refresh dio 401');
            assert.strictEqual(clearSessionCalled, true, 'Debe limpiar sesion');
            assert.strictEqual(navigatedToLogin, true, 'Debe redirigir a /login');
            done();
          }
        });
      });
    });
    test('single-flight: peticiones concurrentes con 401 ejecutan un solo refresh y reintentan ambas', async () => {
      let refreshCallsCount = 0;
      const store = {
        accessToken: () => 'initial-token',
        activeWarehouse: () => null,
        clearSession: () => {}
      };

      const authServiceMock = {
        refreshToken: () => {
          refreshCallsCount++;
          return new Observable((sub: any) => {
            setTimeout(() => {
              sub.next({ access_token: 'new-shared-token-456' });
              sub.complete();
            }, 25);
          });
        }
      };

      const injector = Injector.create({
        providers: [
          { provide: AuthStore, useValue: store },
          { provide: AuthService, useValue: authServiceMock },
          { provide: AuthBroadcastService, useValue: { notifySessionRevoked: () => {} } },
          { provide: Router, useValue: { navigate: () => {} } }
        ]
      });

      const retriedTokens: string[] = [];
      const handleRequest = (url: string) => {
        const req = new HttpRequest('GET', url);
        const nextHandler = (r: HttpRequest<any>) => {
          if (!r.headers.has('X-Refresh-Retry')) {
            return throwError(() => new HttpErrorResponse({ status: 401, statusText: 'Unauthorized' }));
          }
          retriedTokens.push(r.headers.get('Authorization') || '');
          return of({ status: 200 } as any);
        };
        return runInInjectionContext(injector, () => authInterceptor(req, nextHandler));
      };

      const obs1 = handleRequest('/api/v1/resource-1');
      const obs2 = handleRequest('/api/v1/resource-2');

      await Promise.all([firstValueFrom(obs1), firstValueFrom(obs2)]);

      assert.strictEqual(refreshCallsCount, 1, 'Debe ejecutar exactamente un refresh para peticiones concurrentes');
      assert.strictEqual(retriedTokens.length, 2);
      assert.strictEqual(retriedTokens[0], 'Bearer new-shared-token-456');
      assert.strictEqual(retriedTokens[1], 'Bearer new-shared-token-456');
    });
  });
});
