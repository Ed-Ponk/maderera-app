import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { OpeningPendingCostsStore } from './opening-pending-costs.store';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';
import { PendingCostItem } from '../data-access/inventory.models';

describe('OpeningPendingCostsStore', () => {
  let store: OpeningPendingCostsStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let authStore: AuthStore;

  const mockItem: PendingCostItem = {
    seq: 10,
    line_id: 'open-line-1',
    document_id: 'doc-opening-1',
    warehouse_id: 'wh-1',
    variant_id: 'v-1',
    product_name: 'Tablón Tornillo 2x8x10',
    canonical_key: 'tablon:2:8:10',
    quantity: 100,
    created_at: '2026-11-20T10:00:00Z',
    created_by_user_id: 'u-1'
  };

  beforeEach(() => {
    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('idemp-open-cost-1')
    };

    inventoryServiceMock = {
      getOpeningPendingCosts: vi.fn().mockReturnValue(of({ items: [mockItem], next_cursor: null })),
      completeLineCost: vi.fn().mockReturnValue(of({ line_id: 'open-line-1', unit_cost: '22.0000', created_at: '' }))
    };

    TestBed.configureTestingModule({
      providers: [
        OpeningPendingCostsStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(OpeningPendingCostsStore);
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

  it('carga aperturas sin costo y permite completarlas', () => {
    store.loadOpeningPendingCosts();
    expect(inventoryServiceMock.getOpeningPendingCosts).toHaveBeenCalledWith('wh-1', undefined, 50);
    expect(store.items().length).toBe(1);

    store.completeCost('open-line-1', '22.0000');
    expect(inventoryServiceMock.completeLineCost).toHaveBeenCalledWith('open-line-1', '22.0000', 'idemp-open-cost-1');
    expect(store.items().length).toBe(0);
  });

  it('si ya fue completado, recarga la lista', () => {
    inventoryServiceMock.completeLineCost = vi.fn().mockReturnValue(
      throwError(() => ({ error: { error: { code: 'cost_already_completed' } } }))
    );

    store.loadOpeningPendingCosts();
    store.completeCost('open-line-1', '22.0000');

    expect(store.completeError()).toContain('ya contaba con costo asignado');
    expect(inventoryServiceMock.getOpeningPendingCosts).toHaveBeenCalledTimes(2);
  });
});
