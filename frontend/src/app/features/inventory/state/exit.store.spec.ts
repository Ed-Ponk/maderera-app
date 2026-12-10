import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { ExitStore } from './exit.store';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';

describe('ExitStore', () => {
  let store: ExitStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let authStore: AuthStore;

  beforeEach(() => {
    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('exit-idemp-key')
    };

    inventoryServiceMock = {
      registerExit: vi.fn().mockReturnValue(of({ document_id: 'doc-exit', warehouse_id: 'wh-1', status: 'completed', created_at: '' }))
    };

    TestBed.configureTestingModule({
      providers: [
        ExitStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(ExitStore);
    authStore = TestBed.inject(AuthStore);

    authStore.setActiveWarehouse({
      id: 'wh-1',
      code: 'PAITA',
      name: 'Sede Paita',
      address: 'Paita',
      is_main: true,
      is_active: true
    });
  });

  it('permite registrar salida cuando hay stock suficiente', () => {
    authStore.setSession('tok', { id: 'u1', email: 'v@sjt.pe', fullName: 'Ventas', role: 'ventas', mustChangePassword: false, warehouses: ['wh-1'] });

    store.addLine('var-1', 5, 20); // stock 20, sale 5 -> proyectado 15
    expect(store.hasNegativeProjectedStock()).toBe(false);
    expect(store.isFormValid()).toBe(true);

    store.submitExit();
    expect(inventoryServiceMock.registerExit).toHaveBeenCalled();
  });

  it('bloquea terminantemente el envío para encargado_almacen si el saldo proyectado queda negativo', () => {
    authStore.setSession('tok', { id: 'u-enc', email: 'enc@sjt.pe', fullName: 'Encargado', role: 'encargado_almacen', mustChangePassword: false, warehouses: ['wh-1'] });

    store.addLine('var-1', 10, 4); // stock 4, sale 10 -> proyectado -6
    expect(store.hasNegativeProjectedStock()).toBe(true);
    expect(store.isBlockedByNegativeStockRole()).toBe(true);
    expect(store.isFormValid()).toBe(false);

    store.submitExit();
    expect(inventoryServiceMock.registerExit).not.toHaveBeenCalled();
    expect(store.errorMessage()).toContain('no tiene permiso para registrar salidas que dejen el stock en negativo');
  });

  it('exige observación para ventas/dueño/admin si el saldo proyectado queda negativo', () => {
    authStore.setSession('tok', { id: 'u-v', email: 'v@sjt.pe', fullName: 'Ventas', role: 'ventas', mustChangePassword: false, warehouses: ['wh-1'] });

    store.addLine('var-1', 10, 2); // stock 2, sale 10 -> proyectado -8
    expect(store.requiresObservation()).toBe(true);
    expect(store.isFormValid()).toBe(false); // Faltaba observación

    store.setObservations('Salida autorizada de urgencia');
    expect(store.isFormValid()).toBe(true);

    store.submitExit();
    expect(inventoryServiceMock.registerExit).toHaveBeenCalled();
  });
});
