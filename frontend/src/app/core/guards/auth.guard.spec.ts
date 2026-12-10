import type { Mock } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { authGuard } from './auth.guard';
import { AuthStore } from '../state/auth.store';

describe('authGuard', () => {
  let store: AuthStore;
  let routerMock: { navigate: Mock };

  beforeEach(() => {
    routerMock = { navigate: vi.fn() };

    TestBed.configureTestingModule({
      providers: [
        AuthStore,
        { provide: Router, useValue: routerMock }
      ]
    });

    store = TestBed.inject(AuthStore);
  });

  it('permite acceso si hay usuario autenticado y no debe cambiar clave', () => {
    store.setInitializing(false);
    store.setSession('jwt-token', {
      id: '1',
      email: 'd@sjt.pe',
      fullName: 'Dueño',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: []
    });

    const result = TestBed.runInInjectionContext(() => authGuard(null as any, null as any));
    expect(result).toBe(true);
    expect(routerMock.navigate).not.toHaveBeenCalled();
  });

  it('bloquea y redirige a /login si no hay usuario autenticado', () => {
    store.setInitializing(false);

    const result = TestBed.runInInjectionContext(() => authGuard(null as any, null as any));
    expect(result).toBe(false);
    expect(routerMock.navigate).toHaveBeenCalledWith(['/login']);
  });

  it('bloquea y redirige a /cambiar-clave si must_change_password es true', () => {
    store.setInitializing(false);
    store.setSession('jwt-token', {
      id: '1',
      email: 'd@sjt.pe',
      fullName: 'Dueño',
      role: 'dueño',
      mustChangePassword: true,
      warehouses: []
    });

    const result = TestBed.runInInjectionContext(() => authGuard(null as any, null as any));
    expect(result).toBe(false);
    expect(routerMock.navigate).toHaveBeenCalledWith(['/cambiar-clave']);
  });
});
