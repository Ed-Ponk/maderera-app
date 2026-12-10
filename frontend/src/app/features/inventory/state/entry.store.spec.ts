import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { EntryStore } from './entry.store';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';
import { MovementResponse } from '../data-access/inventory.models';

describe('EntryStore', () => {
  let store: EntryStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let authStore: AuthStore;

  let keyCounter = 1;

  beforeEach(() => {
    keyCounter = 1;
    idempotencyServiceMock = {
      generateKey: vi.fn().mockImplementation(() => `key-${keyCounter++}`)
    };

    inventoryServiceMock = {
      registerIngress: vi.fn().mockReturnValue(
        of({
          document_id: 'doc-123',
          warehouse_id: 'wh-1',
          status: 'completed',
          created_at: '2026-11-19T10:00:00Z'
        } as MovementResponse)
      )
    };

    TestBed.configureTestingModule({
      providers: [
        EntryStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(EntryStore);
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

  it('inicializa con una clave de idempotencia generada y estado idle', () => {
    expect(store.currentIdempotencyKey()).toBe('key-1');
    expect(store.status()).toBe('idle');
    expect(store.lines()).toEqual([]);
  });

  it('permite agregar y remover líneas multi-línea', () => {
    store.addLine('var-1', 10, 'Tablón Tornillo', 'tablon:2:8:10', '15.50');
    expect(store.totalLinesCount()).toBe(1);
    expect(store.totalUnitsCount()).toBe(10);
    expect(store.lines()[0].unit_cost).toBe('15.50');

    store.removeLine(0);
    expect(store.totalLinesCount()).toBe(0);
  });

  it('para el rol encargado_almacen, OMITA estrictamente el unit_cost en el envío', () => {
    authStore.setSession('token-encargado', {
      id: 'u-enc',
      email: 'encargado@sjt.pe',
      fullName: 'Encargado',
      role: 'encargado_almacen',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });

    store.addLine('var-1', 20, 'Tablón', 'key-tab', '18.00'); // Intenta pasar costo
    expect(store.lines()[0].unit_cost).toBeUndefined(); // Store debe neutralizarlo

    store.submitIngress();

    expect(inventoryServiceMock.registerIngress).toHaveBeenCalledWith(
      expect.objectContaining({
        lines: [
          {
            variant_id: 'var-1',
            quantity: 20,
            unit_cost: undefined
          }
        ]
      }),
      'key-1'
    );
  });

  it('conserva la misma clave de idempotencia en reintento y renueva tras edición después de error', () => {
    inventoryServiceMock.registerIngress = vi.fn().mockReturnValue(
      throwError(() => ({ error: { error: { code: 'network_timeout', message: 'Timeout' } } }))
    );

    store.addLine('var-1', 5);
    const initialKey = store.currentIdempotencyKey();

    store.submitIngress();
    expect(store.status()).toBe('error');
    // En fallo, la clave inicial se conserva para reintentar exactamente la misma transacción
    expect(store.currentIdempotencyKey()).toBe(initialKey);

    // Si el usuario modifica el formulario (p. ej. cambia cantidad), se renueva la clave
    store.updateLineQuantity(0, 15);
    expect(store.currentIdempotencyKey()).not.toBe(initialKey);
  });

  it('resetForm limpia el estado y genera una nueva clave de idempotencia', () => {
    store.addLine('var-1', 10);
    const keyBefore = store.currentIdempotencyKey();

    store.resetForm();

    expect(store.lines()).toEqual([]);
    expect(store.status()).toBe('idle');
    expect(store.currentIdempotencyKey()).not.toBe(keyBefore);
  });
});
