import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { KardexStore } from './kardex.store';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';
import { KardexEntry } from '../data-access/inventory.models';

describe('KardexStore', () => {
  let store: KardexStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let authStore: AuthStore;

  const mockEntries: KardexEntry[] = [
    {
      seq: 1,
      document_id: 'doc-ing',
      document_type: 'ingreso',
      movement_type: 'entrada',
      reason_code: 'compra_aserradero',
      quantity_delta: 50,
      resulting_stock: 50,
      reference_text: 'Guía-101',
      created_at: '2026-11-19T08:00:00Z'
    },
    {
      seq: 2,
      document_id: 'doc-sal',
      document_type: 'salida',
      movement_type: 'salida',
      reason_code: 'venta_mostrador',
      quantity_delta: -10,
      resulting_stock: 40,
      reference_text: 'Boleta-001',
      created_at: '2026-11-19T09:00:00Z'
    }
  ];

  beforeEach(() => {
    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('rev-idemp-1')
    };

    inventoryServiceMock = {
      getKardex: vi.fn().mockReturnValue(of(mockEntries)),
      registerReversal: vi.fn().mockReturnValue(of({ document_id: 'doc-rev', warehouse_id: 'wh-1', status: 'completed', created_at: '' }))
    };

    TestBed.configureTestingModule({
      providers: [
        KardexStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(KardexStore);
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

  it('selectVariant carga movimientos de kardex', () => {
    store.selectVariant('v-1', 'Tablón Tornillo', 'tablon:2:8:10');

    expect(inventoryServiceMock.getKardex).toHaveBeenCalledWith('wh-1', 'v-1');
    expect(store.entries().length).toBe(2);
    expect(store.status()).toBe('success');
  });

  it('permite revertir documento si el rol es autorizado y refresca el kardex', () => {
    authStore.setSession('token', { id: 'u1', email: 'e@sjt.pe', fullName: 'Encargado', role: 'encargado_almacen', mustChangePassword: false, warehouses: ['wh-1'] });
    store.selectVariant('v-1');

    store.revertDocument('doc-ing', 'anulacion_error', 'Guía anulada por proveedor');

    expect(inventoryServiceMock.registerReversal).toHaveBeenCalledWith(
      { document_id: 'doc-ing', reason_code: 'anulacion_error', observations: 'Guía anulada por proveedor' },
      'rev-idemp-1'
    );
    expect(inventoryServiceMock.getKardex).toHaveBeenCalledTimes(2);
  });
});
