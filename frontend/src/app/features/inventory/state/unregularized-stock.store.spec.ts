import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { UnregularizedStockStore } from './unregularized-stock.store';
import { InventoryService } from '../data-access/inventory.service';
import { AuthStore } from '../../../core/state/auth.store';
import { UnregularizedStockItem } from '../data-access/inventory.models';

describe('UnregularizedStockStore', () => {
  let store: UnregularizedStockStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let authStore: AuthStore;

  const mockItem: UnregularizedStockItem = {
    warehouse_id: 'wh-1',
    warehouse_name: 'Paita',
    variant_id: 'v-1',
    product_name: 'Tablón Tornillo',
    canonical_key: 'tablon:2:8:10',
    current_stock: -5
  };

  beforeEach(() => {
    inventoryServiceMock = {
      getUnregularizedStock: vi.fn().mockReturnValue(of({ items: [mockItem] }))
    };

    TestBed.configureTestingModule({
      providers: [
        UnregularizedStockStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock }
      ]
    });

    store = TestBed.inject(UnregularizedStockStore);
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

  it('carga partidas con saldo negativo para la sede activa', () => {
    store.loadUnregularized();
    expect(inventoryServiceMock.getUnregularizedStock).toHaveBeenCalledWith('wh-1');
    expect(store.items().length).toBe(1);
    expect(store.items()[0].current_stock).toBe(-5);
  });
});
