import { TestBed } from '@angular/core/testing';
import { AuthStore } from './auth.store';

describe('AuthStore', () => {
  let store: AuthStore;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [AuthStore]
    });
    store = TestBed.inject(AuthStore);
  });

  it('inicializa con estado vacío y computados en false', () => {
    expect(store.isAuthenticated()).toBe(false);
    expect(store.role()).toBeNull();
    expect(store.isOwner()).toBe(false);
    expect(store.canViewHealthDetails()).toBe(false);
  });

  it('setSession actualiza estado en memoria y computados de rol dueño', () => {
    store.setSession('test-jwt-token', {
      id: 'u1',
      email: 'dueno@madererasjt.pe',
      fullName: 'Dueño SJT',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: []
    });

    expect(store.isAuthenticated()).toBe(true);
    expect(store.accessToken()).toBe('test-jwt-token');
    expect(store.role()).toBe('dueño');
    expect(store.isOwner()).toBe(true);
    expect(store.canViewHealthDetails()).toBe(true);
  });

  it('setSession con rol administrativo tiene canViewHealthDetails en true y isOwner en false', () => {
    store.setSession('test-token-admin', {
      id: 'u2',
      email: 'admin@madererasjt.pe',
      fullName: 'Administrativo SJT',
      role: 'administrativo',
      mustChangePassword: false,
      warehouses: []
    });

    expect(store.isAuthenticated()).toBe(true);
    expect(store.isOwner()).toBe(false);
    expect(store.canViewHealthDetails()).toBe(true);
  });

  it('setSession con rol ventas no tiene acceso a salud detallada ni es dueño', () => {
    store.setSession('test-token-ventas', {
      id: 'u3',
      email: 'ventas@madererasjt.pe',
      fullName: 'Vendedor',
      role: 'ventas',
      mustChangePassword: false,
      warehouses: []
    });

    expect(store.isAuthenticated()).toBe(true);
    expect(store.isOwner()).toBe(false);
    expect(store.canViewHealthDetails()).toBe(false);
  });

  it('clearSession limpia accessToken, user y sedes en memoria', () => {
    store.setSession('test-jwt', {
      id: 'u1',
      email: 'd@sjt.pe',
      fullName: 'Dueño',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: []
    });
    expect(store.isAuthenticated()).toBe(true);

    store.clearSession();
    expect(store.isAuthenticated()).toBe(false);
    expect(store.accessToken()).toBeNull();
    expect(store.user()).toBeNull();
  });
});
