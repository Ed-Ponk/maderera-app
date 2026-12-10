import type { Mock } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { initializeApp } from './app.initializer';
import { AuthService } from '../services/auth.service';
import { AuthStore } from '../state/auth.store';
import { Warehouse } from '../models/warehouse.models';

describe('initializeApp (Restauración de sesión al recargar)', () => {
  let store: AuthStore;
  let authServiceMock: {
    refreshToken: Mock;
    loadMyWarehouses: Mock;
  };

  const mockWarehouses: Warehouse[] = [
    { id: 'wh-1', code: 'PAITA', name: 'Paita', address: 'Av. Principal', is_main: true, is_active: true },
    { id: 'wh-2', code: 'CHICLAYO', name: 'Chiclayo', address: 'Av. Norte', is_main: false, is_active: true }
  ];

  beforeEach(() => {
    authServiceMock = {
      refreshToken: vi.fn(),
      loadMyWarehouses: vi.fn()
    };

    TestBed.configureTestingModule({
      providers: [
        AuthStore,
        { provide: AuthService, useValue: authServiceMock }
      ]
    });

    store = TestBed.inject(AuthStore);
  });

  it('con cookie válida restaura sesión, hidrata sedes activas y finaliza inicialización', async () => {
    authServiceMock.refreshToken.mockImplementation(() => {
      store.setSession('restored-token-abc', {
        id: 'owner-uuid-1',
        email: 'dueno@madererasjt.pe',
        fullName: 'Dueño',
        role: 'dueño',
        mustChangePassword: false,
        warehouses: ['wh-1', 'wh-2']
      });
      return of({ access_token: 'restored-token-abc' });
    });

    authServiceMock.loadMyWarehouses.mockImplementation(() => {
      store.setWarehouses(mockWarehouses);
      return of(mockWarehouses);
    });

    const initFn = TestBed.runInInjectionContext(() => initializeApp());
    await initFn();

    expect(authServiceMock.refreshToken).toHaveBeenCalledTimes(1);
    expect(authServiceMock.loadMyWarehouses).toHaveBeenCalledTimes(1);
    expect(store.isInitializing()).toBe(false);
    expect(store.isAuthenticated()).toBe(true);
    expect(store.accessToken()).toBe('restored-token-abc');
    expect(store.role()).toBe('dueño');
    expect(store.availableWarehouses().length).toBe(2);
    expect(store.activeWarehouse()?.id).toBe('wh-1');
  });

  it('sin cookie válida o refresh fallido mantiene sesión vacía y finaliza inicialización', async () => {
    authServiceMock.refreshToken.mockReturnValue(throwError(() => ({ status: 401 })));

    const initFn = TestBed.runInInjectionContext(() => initializeApp());
    await initFn();

    expect(authServiceMock.refreshToken).toHaveBeenCalledTimes(1);
    expect(authServiceMock.loadMyWarehouses).not.toHaveBeenCalled();
    expect(store.isInitializing()).toBe(false);
    expect(store.isAuthenticated()).toBe(false);
    expect(store.accessToken()).toBeNull();
    expect(store.user()).toBeNull();
    expect(store.availableWarehouses()).toEqual([]);
  });
});
