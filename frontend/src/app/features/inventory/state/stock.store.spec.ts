import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { StockStore } from './stock.store';
import { InventoryService } from '../data-access/inventory.service';
import { AuthStore } from '../../../core/state/auth.store';
import { StockBalanceItem } from '../data-access/inventory.models';

describe('StockStore', () => {
  let store: StockStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let authStore: AuthStore;

  const mockStock: StockBalanceItem[] = [
    {
      variant_id: 'v1',
      warehouse_id: 'wh-1',
      current_stock: 45,
      updated_at: '2026-11-19T10:00:00Z',
      product_name: 'Tablón Tornillo',
      canonical_key: 'tablon:2:8:10'
    },
    {
      variant_id: 'v2',
      warehouse_id: 'wh-1',
      current_stock: -3,
      updated_at: '2026-11-19T10:00:00Z',
      product_name: 'Triplay Fenólico',
      canonical_key: 'triplay:18:4:8'
    }
  ];

  beforeEach(() => {
    inventoryServiceMock = {
      getStock: vi.fn().mockReturnValue(of(mockStock)),
      getConsolidatedStock: vi.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      providers: [
        StockStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock }
      ]
    });

    store = TestBed.inject(StockStore);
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

  it('inicializa con modo de vista por sede y estado idle', () => {
    expect(store.viewMode()).toBe('warehouse');
    expect(store.warehouseStock()).toEqual([]);
    expect(store.status()).toBe('idle');
  });

  it('carga stock para la sede activa', () => {
    store.loadStockForActiveWarehouse();

    expect(inventoryServiceMock.getStock).toHaveBeenCalledWith('wh-1');
    expect(store.warehouseStock().length).toBe(2);
    expect(store.status()).toBe('success');
  });

  it('filtra por término de búsqueda en memoria', () => {
    store.loadStockForActiveWarehouse();
    store.setSearchTerm('Tornillo');

    expect(store.filteredWarehouseStock().length).toBe(1);
    expect(store.filteredWarehouseStock()[0].product_name).toBe('Tablón Tornillo');
  });

  it('maneja errores del backend al cargar stock', () => {
    inventoryServiceMock.getStock = vi.fn().mockReturnValue(
      throwError(() => ({ error: { error: { message: 'Fallo de conexión' } } }))
    );

    store.loadStockForActiveWarehouse();
    expect(store.status()).toBe('error');
    expect(store.errorMessage()).toBe('Fallo de conexión');
  });
});
