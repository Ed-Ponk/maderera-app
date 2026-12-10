import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { PendingCostsStore } from './pending-costs.store';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';
import { PendingCostItem } from '../data-access/inventory.models';

describe('PendingCostsStore', () => {
  let store: PendingCostsStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let authStore: AuthStore;

  const mockItem: PendingCostItem = {
    seq: 10,
    line_id: 'l-1',
    document_id: 'doc-1',
    warehouse_id: 'wh-1',
    variant_id: 'v-1',
    product_name: 'Tablón Tornillo',
    canonical_key: 'tablon:2:8:10',
    quantity: 25,
    supplier: 'Proveedor Norte',
    created_at: '2026-11-19T10:00:00Z',
    created_by_user_id: 'u-1'
  };

  beforeEach(() => {
    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('cost-idemp-1')
    };

    inventoryServiceMock = {
      getPendingCosts: vi.fn().mockReturnValue(of({ items: [mockItem], next_cursor: 10 })),
      completeLineCost: vi.fn().mockReturnValue(of({ line_id: 'l-1', unit_cost: '15.5000', created_at: '' }))
    };

    TestBed.configureTestingModule({
      providers: [
        PendingCostsStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(PendingCostsStore);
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

  it('carga pendientes con cursor y permite completar costo removiendo la línea', () => {
    store.loadPendingCosts();
    expect(store.items().length).toBe(1);

    store.completeCost('l-1', '15.5000');
    expect(inventoryServiceMock.completeLineCost).toHaveBeenCalledWith('l-1', '15.5000', 'cost-idemp-1');
    expect(store.items().length).toBe(0); // Removida tras éxito
  });

  it('si el costo ya fue completado (409), refresca la bandeja', () => {
    inventoryServiceMock.completeLineCost = vi.fn().mockReturnValue(
      throwError(() => ({ error: { error: { code: 'cost_already_completed' } } }))
    );

    store.loadPendingCosts();
    store.completeCost('l-1', '15.5000');

    expect(store.completeError()).toContain('ya contaba con costo asignado');
    expect(inventoryServiceMock.getPendingCosts).toHaveBeenCalledTimes(2); // Recargó
  });
});
