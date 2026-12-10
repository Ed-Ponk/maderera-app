import type { Mock } from 'vitest';
import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { NEVER } from 'rxjs';
import { httpInterceptors } from '../../app.config';
import { AuthBroadcastService } from '../services/auth.broadcast';
import { AuthService } from '../services/auth.service';
import { AuthStore } from '../state/auth.store';

describe('authInterceptor con la cadena real de interceptores', () => {
  let http: HttpClient;
  let httpMock: HttpTestingController;
  let store: AuthStore;
  let broadcastMock: { onEvent: Mock; notifyLogout: Mock; notifySessionRevoked: Mock };
  let routerMock: { navigate: Mock };

  const unauthorized = () => ({
    error: { code: 'unauthorized', message: 'Token expirado' }
  });

  const sessionPayload = (accessToken: string) => ({
    access_token: accessToken,
    user: {
      id: 'u1',
      email: 'd@sjt.pe',
      full_name: 'Dueño',
      role: 'dueño',
      must_change_password: false,
      warehouses: []
    }
  });

  beforeEach(() => {
    broadcastMock = {
      onEvent: vi.fn().mockReturnValue(NEVER),
      notifyLogout: vi.fn(),
      notifySessionRevoked: vi.fn()
    };
    routerMock = { navigate: vi.fn() };

    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors(httpInterceptors)),
        provideHttpClientTesting(),
        AuthStore,
        AuthService,
        { provide: Router, useValue: routerMock },
        { provide: AuthBroadcastService, useValue: broadcastMock }
      ]
    });

    http = TestBed.inject(HttpClient);
    httpMock = TestBed.inject(HttpTestingController);
    store = TestBed.inject(AuthStore);
    store.setSession('expired-token', {
      id: 'u1',
      email: 'd@sjt.pe',
      fullName: 'Dueño',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: []
    });
    store.setWarehouses([{
      id: 'wh-paita-uuid',
      code: 'PAITA',
      name: 'Paita',
      address: '',
      is_main: true,
      is_active: true
    }]);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('renueva la sesión y reintenta una petición protegida que recibe 401 en la cadena real', () => {
    let received: unknown;
    http.get('/api/v1/resource').subscribe((value) => {
      received = value;
    });

    const original = httpMock.expectOne('/api/v1/resource');
    expect(original.request.headers.get('Authorization')).toBe('Bearer expired-token');
    expect(original.request.headers.get('X-Warehouse-Id')).toBe('wh-paita-uuid');
    original.flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    const refresh = httpMock.expectOne('/api/v1/auth/refresh');
    expect(refresh.request.method).toBe('POST');
    refresh.flush(sessionPayload('new-access-token'));

    const retry = httpMock.expectOne('/api/v1/resource');
    expect(retry.request.headers.get('Authorization')).toBe('Bearer new-access-token');
    retry.flush({ ok: true });

    expect(received).toEqual({ ok: true });
    expect(store.accessToken()).toBe('new-access-token');
    expect(httpMock.match('/api/v1/auth/refresh')).toHaveLength(0);
  });

  it('no dispara refresh ante un 401 de login', () => {
    let capturedStatus: number | undefined;
    http.post('/api/v1/auth/login', { email: 'd@sjt.pe' }).subscribe({
      error: (error: { status?: number }) => {
        capturedStatus = error.status;
      }
    });

    const request = httpMock.expectOne('/api/v1/auth/login');
    request.flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    expect(capturedStatus).toBe(401);
    expect(httpMock.match('/api/v1/auth/refresh')).toHaveLength(0);
    expect(routerMock.navigate).toHaveBeenCalledWith(['/login']);
  });

  it('no genera ciclo de renovación ante un 401 del propio refresh', () => {
    let capturedStatus: number | undefined;
    http.post('/api/v1/auth/refresh', {}).subscribe({
      error: (error: { status?: number }) => {
        capturedStatus = error.status;
      }
    });

    const request = httpMock.expectOne('/api/v1/auth/refresh');
    request.flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    expect(capturedStatus).toBe(401);
    expect(httpMock.match('/api/v1/auth/refresh')).toHaveLength(0);
    expect(store.isAuthenticated()).toBe(false);
  });

  it('mantiene el comportamiento de errorInterceptor para errores que no son 401', () => {
    let capturedError: { status?: number; code?: string } | undefined;
    http.get('/api/v1/resource').subscribe({
      error: (error: { status?: number; code?: string }) => {
        capturedError = error;
      }
    });

    const request = httpMock.expectOne('/api/v1/resource');
    request.flush('falló', { status: 500, statusText: 'Internal Server Error' });

    expect(capturedError?.status).toBe(500);
    expect(capturedError?.code).toBe('internal_error');
    expect(store.accessToken()).toBe('expired-token');
    expect(httpMock.match('/api/v1/auth/refresh')).toHaveLength(0);
  });

  it('no renueva dos veces cuando el reintento también responde 401', () => {
    let capturedStatus: number | undefined;
    http.get('/api/v1/resource').subscribe({
      error: (error: { status?: number }) => {
        capturedStatus = error.status;
      }
    });

    httpMock.expectOne('/api/v1/resource').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });
    httpMock.expectOne('/api/v1/auth/refresh').flush(sessionPayload('new-access-token'));
    httpMock.expectOne('/api/v1/resource').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    expect(capturedStatus).toBe(401);
    expect(httpMock.match('/api/v1/auth/refresh')).toHaveLength(0);
    expect(store.isAuthenticated()).toBe(false);
    expect(broadcastMock.notifySessionRevoked).toHaveBeenCalledTimes(1);
  });

  it('resuelve peticiones concurrentes con un solo refresh exitoso', () => {
    const results: Array<{ ok?: unknown; error?: unknown }> = [{}, {}];
    http.get('/api/v1/resource-1').subscribe({
      next: (value) => { results[0] = { ok: value }; },
      error: (error) => { results[0] = { error }; }
    });
    http.get('/api/v1/resource-2').subscribe({
      next: (value) => { results[1] = { ok: value }; },
      error: (error) => { results[1] = { error }; }
    });

    httpMock.expectOne('/api/v1/resource-1').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });
    httpMock.expectOne('/api/v1/resource-2').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    const refreshes = httpMock.match('/api/v1/auth/refresh');
    expect(refreshes).toHaveLength(1);
    refreshes[0].flush(sessionPayload('shared-access-token'));

    const retry1 = httpMock.expectOne('/api/v1/resource-1');
    const retry2 = httpMock.expectOne('/api/v1/resource-2');
    expect(retry1.request.headers.get('Authorization')).toBe('Bearer shared-access-token');
    expect(retry2.request.headers.get('Authorization')).toBe('Bearer shared-access-token');
    retry1.flush({ resource: 1 });
    retry2.flush({ resource: 2 });

    expect(results[0]).toEqual({ ok: { resource: 1 } });
    expect(results[1]).toEqual({ ok: { resource: 2 } });
  });

  it('termina todas las peticiones concurrentes cuando el refresh responde 401', () => {
    const errors: unknown[] = [];
    http.get('/api/v1/resource-1').subscribe({ error: (error) => errors.push(error) });
    http.get('/api/v1/resource-2').subscribe({ error: (error) => errors.push(error) });

    httpMock.expectOne('/api/v1/resource-1').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });
    httpMock.expectOne('/api/v1/resource-2').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    const refreshes = httpMock.match('/api/v1/auth/refresh');
    expect(refreshes).toHaveLength(1);
    refreshes[0].flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    expect(errors).toHaveLength(2);
    expect((errors[0] as { status?: number; code?: string }).status).toBe(401);
    expect((errors[0] as { status?: number; code?: string }).code).toBe('unauthorized');
    expect((errors[1] as { status?: number; code?: string }).code).toBe('unauthorized');
    expect(httpMock.match('/api/v1/resource-1')).toHaveLength(0);
    expect(httpMock.match('/api/v1/resource-2')).toHaveLength(0);
    expect(store.isAuthenticated()).toBe(false);
    expect(broadcastMock.notifySessionRevoked).toHaveBeenCalledTimes(1);
  });

  it('no cierra la sesión ante un fallo transitorio del refresh', () => {
    const errors: unknown[] = [];
    http.get('/api/v1/resource-1').subscribe({ error: (error) => errors.push(error) });
    http.get('/api/v1/resource-2').subscribe({ error: (error) => errors.push(error) });

    httpMock.expectOne('/api/v1/resource-1').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });
    httpMock.expectOne('/api/v1/resource-2').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    const refreshes = httpMock.match('/api/v1/auth/refresh');
    expect(refreshes).toHaveLength(1);
    refreshes[0].flush(
      { error: { code: 'service_degraded', message: 'Servicio degradado' } },
      { status: 503, statusText: 'Service Unavailable' }
    );

    expect(errors).toHaveLength(2);
    expect((errors[0] as { status?: number; code?: string }).status).toBe(503);
    expect((errors[0] as { status?: number; code?: string }).code).toBe('service_degraded');
    expect(store.accessToken()).toBe('expired-token');
    expect(broadcastMock.notifySessionRevoked).not.toHaveBeenCalled();
    expect(httpMock.match('/api/v1/resource-1')).toHaveLength(0);
    expect(httpMock.match('/api/v1/resource-2')).toHaveLength(0);
  });

  it('no cierra la sesión ni reintenta ante un error de red del refresh', () => {
    const errors: unknown[] = [];
    http.get('/api/v1/resource-1').subscribe({ error: (error) => errors.push(error) });
    http.get('/api/v1/resource-2').subscribe({ error: (error) => errors.push(error) });

    httpMock.expectOne('/api/v1/resource-1').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });
    httpMock.expectOne('/api/v1/resource-2').flush(unauthorized(), { status: 401, statusText: 'Unauthorized' });

    const refreshes = httpMock.match('/api/v1/auth/refresh');
    expect(refreshes).toHaveLength(1);
    refreshes[0].error(new ProgressEvent('error'));

    expect(errors).toHaveLength(2);
    expect((errors[0] as { status?: number; code?: string }).status).toBe(0);
    expect((errors[0] as { status?: number; code?: string }).code).toBe('network_error');
    expect((errors[1] as { status?: number; code?: string }).code).toBe('network_error');
    expect(store.accessToken()).toBe('expired-token');
    expect(broadcastMock.notifySessionRevoked).not.toHaveBeenCalled();
    expect(httpMock.match('/api/v1/resource-1')).toHaveLength(0);
    expect(httpMock.match('/api/v1/resource-2')).toHaveLength(0);
  });
});
