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

  it('setSession con rol encargado_almacen tiene isOwner y canViewHealthDetails en false', () => {
    store.setSession('test-token-encargado', {
      id: 'u4',
      email: 'encargado@madererasjt.pe',
      fullName: 'Encargado',
      role: 'encargado_almacen',
      mustChangePassword: false,
      warehouses: ['wh-2']
    });

    expect(store.isAuthenticated()).toBe(true);
    expect(store.role()).toBe('encargado_almacen');
    expect(store.isOwner()).toBe(false);
    expect(store.canViewCosts()).toBe(false);
    expect(store.canViewHealthDetails()).toBe(false);
  });

  it('setWarehouses expone solo las sedes asignadas al usuario, selecciona la principal por defecto y permite cambiarla', () => {
    const whMain = { id: 'wh-1', code: 'PAITA', name: 'Paita', address: '', is_main: true, is_active: true };
    const whSec = { id: 'wh-2', code: 'CHICLAYO', name: 'Chiclayo', address: '', is_main: false, is_active: true };

    store.setWarehouses([whSec, whMain]);

    expect(store.availableWarehouses()).toEqual([whSec, whMain]);
    expect(store.activeWarehouse()?.id).toBe('wh-1');

    store.setActiveWarehouse(whSec);
    expect(store.activeWarehouse()?.id).toBe('wh-2');

    // Si las sedes disponibles cambian y la activa ya no está asignada, reasigna automáticamente
    store.setWarehouses([whMain]);
    expect(store.activeWarehouse()?.id).toBe('wh-1');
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
