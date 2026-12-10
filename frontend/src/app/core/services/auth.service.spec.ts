import type { Mock } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Router } from '@angular/router';
import { AuthService } from './auth.service';
import { AuthStore } from '../state/auth.store';
import { AuthBroadcastService } from './auth.broadcast';
import { NEVER } from 'rxjs';

describe('AuthService', () => {
  let service: AuthService;
  let store: AuthStore;
  let httpMock: HttpTestingController;
  let routerMock: { navigate: Mock };

  beforeEach(() => {
    routerMock = { navigate: vi.fn() };

    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        AuthService,
        AuthStore,
        { provide: Router, useValue: routerMock },
        {
          provide: AuthBroadcastService,
          useValue: {
            onEvent: () => NEVER,
            notifyLogout: vi.fn(),
            notifySessionRevoked: vi.fn()
          }
        }
      ]
    });

    service = TestBed.inject(AuthService);
    store = TestBed.inject(AuthStore);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  for (const role of ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] as const) {
    it(`refreshToken restaura access_token, usuario y sedes para el rol "${role}"`, () => {
      let restoredRole: string | undefined;
      service.refreshToken().subscribe((res) => {
        restoredRole = res.user.role;
      });

      const req = httpMock.expectOne('/api/v1/auth/refresh');
      expect(req.request.method).toBe('POST');
      expect(req.request.withCredentials).toBe(true);

      const expectedWarehouses = role === 'dueño' ? [] : ['wh-1'];
      req.flush({
        access_token: `jwt-${role}`,
        user: {
          id: `u-${role}`,
          email: `${role}@sjt.pe`,
          full_name: `Usuario ${role}`,
          role,
          must_change_password: false,
          warehouses: expectedWarehouses
        }
      });

      expect(restoredRole).toBe(role);
      expect(store.isAuthenticated()).toBe(true);
      expect(store.accessToken()).toBe(`jwt-${role}`);
      expect(store.role()).toBe(role);
      expect(store.user()?.warehouses).toEqual(expectedWarehouses);
    });
  }

  it('refreshToken rechaza respuesta incompleta si falta access_token o user', () => {
    let capturedError: Error | null = null;
    service.refreshToken().subscribe({
      error: (err) => {
        capturedError = err;
      }
    });

    const req = httpMock.expectOne('/api/v1/auth/refresh');
    req.flush({ access_token: 'only-token' });

    expect(capturedError).toBeTruthy();
    expect(store.isAuthenticated()).toBe(false);
  });

  it('changePassword consume la nueva sesión con setSession sin reutilizar el token viejo', () => {
    store.setSession('old-access-token', {
      id: 'u-1',
      email: 'empleado@sjt.pe',
      fullName: 'Empleado',
      role: 'ventas',
      mustChangePassword: true,
      warehouses: ['wh-1']
    });

    let completed = false;
    service.changePassword('ClaveVieja2026!', 'ClaveNuevaSegura2026!').subscribe((res) => {
      completed = true;
      expect(res.access_token).toBe('new-access-token-v2');
      expect(res.user.must_change_password).toBe(false);
    });

    const req = httpMock.expectOne('/api/v1/auth/change-password');
    expect(req.request.method).toBe('POST');
    expect(req.request.withCredentials).toBe(true);
    expect(req.request.body).toEqual({
      current_password: 'ClaveVieja2026!',
      new_password: 'ClaveNuevaSegura2026!'
    });

    req.flush({
      access_token: 'new-access-token-v2',
      user: {
        id: 'u-1',
        email: 'empleado@sjt.pe',
        full_name: 'Empleado',
        role: 'ventas',
        must_change_password: false,
        warehouses: ['wh-1', 'wh-2']
      }
    });

    const warehousesReq = httpMock.expectOne('/api/v1/warehouses/my-warehouses');
    warehousesReq.flush([{
      id: 'wh-1',
      code: 'PAITA',
      name: 'Paita',
      address: '',
      is_main: true,
      is_active: true
    }]);

    expect(completed).toBe(true);
    expect(store.accessToken()).toBe('new-access-token-v2');
    expect(store.accessToken()).not.toBe('old-access-token');
    expect(store.mustChangePassword()).toBe(false);
    expect(store.user()?.warehouses).toEqual(['wh-1', 'wh-2']);
    expect(store.availableWarehouses()).toHaveLength(1);
    expect(store.activeWarehouse()?.id).toBe('wh-1');
    expect(routerMock.navigate).toHaveBeenCalledWith(['/']);
  });

  it('changePassword rechaza respuesta inválida si falta access_token o user y no sobreescribe sesión', () => {
    store.setSession('old-access-token', {
      id: 'u-1',
      email: 'empleado@sjt.pe',
      fullName: 'Empleado',
      role: 'ventas',
      mustChangePassword: true,
      warehouses: ['wh-1']
    });

    let capturedError: Error | null = null;
    service.changePassword('ClaveVieja2026!', 'ClaveNuevaSegura2026!').subscribe({
      error: (err) => {
        capturedError = err;
      }
    });

    const req = httpMock.expectOne('/api/v1/auth/change-password');
    req.flush({ status: 'ok' });

    expect(capturedError).toBeTruthy();
    expect(store.accessToken()).toBe('old-access-token');
    expect(store.mustChangePassword()).toBe(true);
    expect(routerMock.navigate).not.toHaveBeenCalled();
  });

  it('changePassword hidrata sesión sin sedes asignadas', () => {
    let completed = false;
    service.changePassword('ClaveVieja2026!', 'ClaveNuevaSegura2026!').subscribe(() => {
      completed = true;
    });

    httpMock.expectOne('/api/v1/auth/change-password').flush({
      access_token: 'new-access-token-v3',
      user: {
        id: 'u-1',
        email: 'empleado@sjt.pe',
        full_name: 'Empleado',
        role: 'ventas',
        must_change_password: false,
        warehouses: []
      }
    });
    httpMock.expectOne('/api/v1/warehouses/my-warehouses').flush([]);

    expect(completed).toBe(true);
    expect(store.accessToken()).toBe('new-access-token-v3');
    expect(store.availableWarehouses()).toEqual([]);
    expect(store.activeWarehouse()).toBeNull();
    expect(routerMock.navigate).toHaveBeenCalledWith(['/']);
  });

  it('changePassword no reporta éxito ni navega si falla la carga de sedes', () => {
    let capturedError: { status?: number } | undefined;
    service.changePassword('ClaveVieja2026!', 'ClaveNuevaSegura2026!').subscribe({
      error: (err: { status?: number }) => {
        capturedError = err;
      }
    });

    httpMock.expectOne('/api/v1/auth/change-password').flush({
      access_token: 'new-access-token-v4',
      user: {
        id: 'u-1',
        email: 'empleado@sjt.pe',
        full_name: 'Empleado',
        role: 'ventas',
        must_change_password: false,
        warehouses: ['wh-1']
      }
    });
    httpMock.expectOne('/api/v1/warehouses/my-warehouses').flush('falló', { status: 500, statusText: 'Internal Server Error' });

    expect(capturedError).toBeTruthy();
    expect(capturedError?.status).toBe(500);
    expect(store.accessToken()).toBe('new-access-token-v4');
    expect(store.activeWarehouse()).toBeNull();
    expect(routerMock.navigate).not.toHaveBeenCalled();
  });
});
