import type { Mock } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { Router, ActivatedRouteSnapshot } from '@angular/router';
import { roleGuard } from './role.guard';
import { AuthStore } from '../state/auth.store';

describe('roleGuard', () => {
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

  it('permite acceso si el rol del store coincide con los permitidos', () => {
    store.setSession('jwt-token', {
      id: '1',
      email: 'd@sjt.pe',
      fullName: 'Dueño',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: []
    });

    const route = { data: { roles: ['dueño'] } } as unknown as ActivatedRouteSnapshot;

    const result = TestBed.runInInjectionContext(() => roleGuard(route, null as any));
    expect(result).toBe(true);
    expect(routerMock.navigate).not.toHaveBeenCalled();
  });

  it('bloquea y redirige a / si el rol no tiene permiso', () => {
    store.setSession('jwt-token', {
      id: '2',
      email: 'v@sjt.pe',
      fullName: 'Vendedor',
      role: 'ventas',
      mustChangePassword: false,
      warehouses: []
    });

    const route = { data: { roles: ['dueño'] } } as unknown as ActivatedRouteSnapshot;

    const result = TestBed.runInInjectionContext(() => roleGuard(route, null as any));
    expect(result).toBe(false);
    expect(routerMock.navigate).toHaveBeenCalledWith(['/']);
  });
});
