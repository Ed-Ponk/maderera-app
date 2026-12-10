import type { Mock } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { passwordChangeGuard } from './password-change.guard';
import { AuthStore } from '../state/auth.store';

describe('passwordChangeGuard', () => {
  let store: AuthStore;
  let routerMock: { navigate: Mock };

  beforeEach(() => {
    routerMock = { navigate: vi.fn() };
    TestBed.configureTestingModule({
      providers: [AuthStore, { provide: Router, useValue: routerMock }]
    });
    store = TestBed.inject(AuthStore);
  });

  it('permite /cambiar-clave cuando está autenticado y mustChangePassword es true', () => {
    store.setInitializing(false);
    store.setSession('jwt', {
      id: 'u1',
      email: 'v@sjt.pe',
      fullName: 'Ventas',
      role: 'ventas',
      mustChangePassword: true,
      warehouses: []
    });

    const result = TestBed.runInInjectionContext(() => passwordChangeGuard(null as any, null as any));
    expect(result).toBe(true);
    expect(routerMock.navigate).not.toHaveBeenCalled();
  });

  it('bloquea y redirige a / si mustChangePassword es false', () => {
    store.setInitializing(false);
    store.setSession('jwt', {
      id: 'u1',
      email: 'v@sjt.pe',
      fullName: 'Ventas',
      role: 'ventas',
      mustChangePassword: false,
      warehouses: []
    });

    const result = TestBed.runInInjectionContext(() => passwordChangeGuard(null as any, null as any));
    expect(result).toBe(false);
    expect(routerMock.navigate).toHaveBeenCalledWith(['/']);
  });

  it('bloquea y redirige a /login si no está autenticado', () => {
    store.setInitializing(false);

    const result = TestBed.runInInjectionContext(() => passwordChangeGuard(null as any, null as any));
    expect(result).toBe(false);
    expect(routerMock.navigate).toHaveBeenCalledWith(['/login']);
  });
});
