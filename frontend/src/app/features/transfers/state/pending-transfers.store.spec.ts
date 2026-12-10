import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { PendingTransfersStore } from './pending-transfers.store';
import { TransfersService } from '../data-access/transfers.service';
import { AuthStore } from '../../../core/state/auth.store';
import { IdempotencyService } from '../../../core/services/idempotency.service';
import { Transfer } from '../data-access/transfers.models';

describe('PendingTransfersStore', () => {
  let store: PendingTransfersStore;
  let transfersServiceMock: Mocked<Partial<TransfersService>>;
  let authStore: AuthStore;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;

  const mockTransfers: Transfer[] = [
    {
      id: 't-1',
      dispatch_document_id: 'doc-1',
      origin_warehouse_id: 'wh-paita',
      destination_warehouse_id: 'wh-talara',
      status: 'despachada',
      dispatched_at: '2026-11-20T10:00:00Z',
      lines: []
    },
    {
      id: 't-2',
      dispatch_document_id: 'doc-2',
      origin_warehouse_id: 'wh-talara',
      destination_warehouse_id: 'wh-paita',
      status: 'recibida',
      dispatched_at: '2026-11-19T10:00:00Z',
      received_at: '2026-11-19T12:00:00Z',
      lines: []
    }
  ];

  beforeEach(() => {
    transfersServiceMock = {
      getTransfers: vi.fn().mockReturnValue(of(mockTransfers)),
      cancelTransfer: vi.fn().mockReturnValue(of(mockTransfers[0]))
    };

    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('mock-uuid'),
      getOrCreateKey: vi.fn().mockReturnValue('mock-idemp-key'),
      renewKey: vi.fn().mockReturnValue('mock-renewed-key')
    };

    TestBed.configureTestingModule({
      providers: [
        PendingTransfersStore,
        AuthStore,
        { provide: TransfersService, useValue: transfersServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(PendingTransfersStore);
    authStore = TestBed.inject(AuthStore);

    authStore.setActiveWarehouse({
      id: 'wh-talara',
      name: 'Sede Talara',
      code: 'TAL',
      address: 'Talara',
      is_main: false,
      is_active: true
    });
  });

  it('debe cargar transferencias filtrando por sede activa', () => {
    store.loadTransfers();
    expect(transfersServiceMock.getTransfers).toHaveBeenCalledWith({ warehouse_id: 'wh-talara' });
    expect(store.transfers().length).toBe(2);
    expect(store.isLoading()).toBe(false);
  });

  it('debe filtrar en pendingReceipts solo las despachadas con destino a la sede activa', () => {
    store.loadTransfers();
    // wh-talara is destination of t-1
    const pending = store.pendingReceipts();
    expect(pending.length).toBe(1);
    expect(pending[0].id).toBe('t-1');
  });

  it('debe cambiar de tab y filtrar por estado', () => {
    store.loadTransfers();
    store.setStatusTab('recibida');
    expect(store.selectedStatusTab()).toBe('recibida');
    const filtered = store.filteredTransfers();
    expect(filtered.length).toBe(1);
    expect(filtered[0].id).toBe('t-2');
  });

  it('debe exigir observación obligatoria para anular una transferencia', () => {
    const t = mockTransfers[0];
    store.openCancelModal(t);
    expect(store.cancelingTransfer()).toBe(t);

    store.confirmCancel();
    expect(store.cancelError()).toContain('observación es obligatoria');
    expect(transfersServiceMock.cancelTransfer).not.toHaveBeenCalled();

    store.setCancelObservation('   ');
    store.confirmCancel();
    expect(store.cancelError()).toContain('observación es obligatoria');

    store.setCancelObservation('Se despachó por error');
    store.confirmCancel();
    expect(transfersServiceMock.cancelTransfer).toHaveBeenCalledWith(
      't-1',
      { observations: 'Se despachó por error' },
      'mock-idemp-key'
    );
    expect(idempotencyServiceMock.renewKey).toHaveBeenCalledWith('cancel_transfer_t-1');
  });

  it('debe verificar permisos de anulación según rol', () => {
    const t = mockTransfers[0]; // origin: wh-paita, dest: wh-talara

    authStore.setSession('token', {
      id: 'u1',
      fullName: 'Vendedor',
      role: 'ventas',
      email: 'v@test.com',
      mustChangePassword: false,
      warehouses: ['wh-talara']
    });
    expect(store.canCancel(t)).toBe(false);

    authStore.setSession('token', {
      id: 'u2',
      fullName: 'Administrador',
      role: 'administrativo',
      email: 'a@test.com',
      mustChangePassword: false,
      warehouses: ['wh-talara']
    });
    expect(store.canCancel(t)).toBe(true);

    authStore.setSession('token', {
      id: 'u3',
      fullName: 'Encargado Almacén',
      role: 'encargado_almacen',
      email: 'e@test.com',
      mustChangePassword: false,
      warehouses: ['wh-talara']
    });
    // Active warehouse is wh-talara, but origin is wh-paita -> cannot cancel
    expect(store.canCancel(t)).toBe(false);

    // If active warehouse is origin wh-paita -> can cancel
    authStore.setActiveWarehouse({
      id: 'wh-paita',
      name: 'Sede Paita',
      code: 'PAI',
      address: 'Paita',
      is_main: true,
      is_active: true
    });
    expect(store.canCancel(t)).toBe(true);
  });
});
