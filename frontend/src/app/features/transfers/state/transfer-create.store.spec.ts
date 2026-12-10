import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { Router } from '@angular/router';
import { TransferCreateStore } from './transfer-create.store';
import { TransfersService } from '../data-access/transfers.service';
import { AuthStore } from '../../../core/state/auth.store';
import { IdempotencyService } from '../../../core/services/idempotency.service';
import { Warehouse } from '../../../core/models/warehouse.models';

describe('TransferCreateStore', () => {
  let store: TransferCreateStore;
  let transfersServiceMock: Mocked<Partial<TransfersService>>;
  let authStore: AuthStore;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let routerMock: Mocked<Partial<Router>>;

  const mockWarehouses: Warehouse[] = [
    {
      id: 'wh-paita',
      name: 'Sede Paita',
      code: 'PAI',
      address: 'Paita',
      is_main: true,
      is_active: true
    },
    {
      id: 'wh-talara',
      name: 'Sede Talara',
      code: 'TAL',
      address: 'Talara',
      is_main: false,
      is_active: true
    }
  ];

  beforeEach(() => {
    transfersServiceMock = {
      dispatchTransfer: vi.fn().mockReturnValue(of({
        id: 'trf-new',
        dispatch_document_id: 'doc-9',
        origin_warehouse_id: 'wh-paita',
        destination_warehouse_id: 'wh-talara',
        status: 'despachada',
        dispatched_at: '2026-11-20T10:00:00Z',
        lines: []
      }))
    };

    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('mock-uuid'),
      getOrCreateKey: vi.fn().mockReturnValue('mock-idemp-key'),
      renewKey: vi.fn().mockReturnValue('mock-renewed-key')
    };

    routerMock = {
      navigate: vi.fn()
    };

    TestBed.configureTestingModule({
      providers: [
        TransferCreateStore,
        AuthStore,
        { provide: TransfersService, useValue: transfersServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock },
        { provide: Router, useValue: routerMock }
      ]
    });

    store = TestBed.inject(TransferCreateStore);
    authStore = TestBed.inject(AuthStore);

    authStore.setWarehouses(mockWarehouses);
    authStore.setActiveWarehouse(mockWarehouses[0]); // Sede Paita
  });

  it('debe filtrar sedes destino excluyendo la sede origen activa', () => {
    expect(store.originWarehouse()?.id).toBe('wh-paita');
    const destinations = store.availableDestinationWarehouses();
    expect(destinations.length).toBe(1);
    expect(destinations[0].id).toBe('wh-talara');
  });

  it('debe controlar canSubmit según destino y líneas válidas', () => {
    expect(store.canSubmit()).toBe(false);

    store.setDestinationWarehouse('wh-talara');
    expect(store.canSubmit()).toBe(false); // No lines yet

    store.addLine('v1', 'Tablón Tornillo', 'tablon:2:8:10', 5);
    expect(store.canSubmit()).toBe(true);

    // Si la cantidad es 0 -> no puede enviar
    store.updateLineQuantity(0, 0);
    // Note: updateLineQuantity sanitizes to Math.max(1, qty)
    expect(store.lines()[0].quantity).toBe(1);
    expect(store.canSubmit()).toBe(true);

    store.removeLine(0);
    expect(store.canSubmit()).toBe(false);
  });

  it('debe acumular cantidad si se agrega la misma variante', () => {
    store.addLine('v1', 'Tablón Tornillo', 'tablon:2:8:10', 4);
    store.addLine('v1', 'Tablón Tornillo', 'tablon:2:8:10', 6);

    expect(store.lines().length).toBe(1);
    expect(store.lines()[0].quantity).toBe(10);
  });

  it('debe despachar transferencia con idempotencia y renovar clave al terminar', () => {
    store.setDestinationWarehouse('wh-talara');
    store.addLine('v1', 'Tablón Tornillo', 'tablon:2:8:10', 12);

    store.submitDispatch();

    expect(transfersServiceMock.dispatchTransfer).toHaveBeenCalledWith(
      {
        origin_warehouse_id: 'wh-paita',
        destination_warehouse_id: 'wh-talara',
        lines: [{ variant_id: 'v1', quantity: 12 }]
      },
      'mock-idemp-key'
    );
    expect(idempotencyServiceMock.renewKey).toHaveBeenCalledWith('dispatch_transfer');
    expect(store.isSuccess()).toBe(true);
  });
});
