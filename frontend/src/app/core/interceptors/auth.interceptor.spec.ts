import { TestBed } from '@angular/core/testing';
import { HttpRequest, HttpErrorResponse } from '@angular/common/http';
import { Router } from '@angular/router';
import { of, throwError, Observable, firstValueFrom } from 'rxjs';
import { authInterceptor } from './auth.interceptor';
import { AuthStore } from '../state/auth.store';
import { AuthService } from '../services/auth.service';
import { AuthBroadcastService } from '../services/auth.broadcast';

describe('authInterceptor', () => {
  let store: AuthStore;
  let authServiceMock: { refreshToken: jest.Mock };
  let broadcastMock: { notifySessionRevoked: jest.Mock };
  let routerMock: { navigate: jest.Mock };

  beforeEach(() => {
    authServiceMock = { refreshToken: jest.fn() };
    broadcastMock = { notifySessionRevoked: jest.fn() };
    routerMock = { navigate: jest.fn() };

    TestBed.configureTestingModule({
      providers: [
        AuthStore,
        { provide: AuthService, useValue: authServiceMock },
        { provide: AuthBroadcastService, useValue: broadcastMock },
        { provide: Router, useValue: routerMock }
      ]
    });

    store = TestBed.inject(AuthStore);
  });

  it('adjunta Bearer token y X-Warehouse-Id si existen en el store', (done) => {
    store.setSession('real-jwt-token-xyz', {
      id: 'u1',
      email: 'd@sjt.pe',
      fullName: 'Dueño',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: []
    });
    store.setActiveWarehouse({
      id: 'wh-paita-uuid',
      code: 'PAITA',
      name: 'Paita',
      address: '',
      is_main: true,
      is_active: true
    });

    const originalReq = new HttpRequest('GET', '/api/v1/health');
    const nextHandler = (req: HttpRequest<any>) => {
      expect(req.headers.get('Authorization')).toBe('Bearer real-jwt-token-xyz');
      expect(req.headers.get('X-Warehouse-Id')).toBe('wh-paita-uuid');
      done();
      return of({} as any);
    };

    TestBed.runInInjectionContext(() => authInterceptor(originalReq, nextHandler).subscribe());
  });

  it('no reintenta si el 401 proviene de /api/v1/auth/refresh (protección bucle)', (done) => {
    const refreshReq = new HttpRequest('POST', '/api/v1/auth/refresh', {});
    const nextHandler = () => throwError(() => new HttpErrorResponse({ status: 401, statusText: 'Unauthorized' }));

    TestBed.runInInjectionContext(() => {
      authInterceptor(refreshReq, nextHandler).subscribe({
        error: () => {
          expect(authServiceMock.refreshToken).not.toHaveBeenCalled();
          expect(store.isAuthenticated()).toBe(false);
          expect(routerMock.navigate).toHaveBeenCalledWith(['/login']);
          done();
        }
      });
    });
  });

  it('single-flight: peticiones concurrentes con 401 ejecutan un solo refresh y reintentan ambas', async () => {
    let refreshCalls = 0;
    authServiceMock.refreshToken.mockImplementation(() => {
      refreshCalls++;
      return new Observable((sub) => {
        setTimeout(() => {
          sub.next({ access_token: 'new-shared-token-456' });
          sub.complete();
        }, 20);
      });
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
      return TestBed.runInInjectionContext(() => authInterceptor(req, nextHandler));
    };

    const obs1 = handleRequest('/api/v1/resource-1');
    const obs2 = handleRequest('/api/v1/resource-2');

    await Promise.all([firstValueFrom(obs1), firstValueFrom(obs2)]);

    expect(refreshCalls).toBe(1);
    expect(retriedTokens.length).toBe(2);
    expect(retriedTokens[0]).toBe('Bearer new-shared-token-456');
    expect(retriedTokens[1]).toBe('Bearer new-shared-token-456');
  });
});
