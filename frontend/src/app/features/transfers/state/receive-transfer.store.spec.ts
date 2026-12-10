import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { Router } from '@angular/router';
import { ReceiveTransferStore } from './receive-transfer.store';
import { TransfersService } from '../data-access/transfers.service';
import { IdempotencyService } from '../../../core/services/idempotency.service';
import { Transfer } from '../data-access/transfers.models';

describe('ReceiveTransferStore', () => {
  let store: ReceiveTransferStore;
  let transfersServiceMock: Mocked<Partial<TransfersService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let routerMock: Mocked<Partial<Router>>;

  const mockTransfer: Transfer = {
    id: 'trf-123',
    dispatch_document_id: 'doc-1',
    origin_warehouse_id: 'wh-paita',
    destination_warehouse_id: 'wh-talara',
    status: 'despachada',
    dispatched_at: '2026-11-20T10:00:00Z',
    lines: [
      {
        id: 'line-1',
        transfer_id: 'trf-123',
        variant_id: 'var-1',
        quantity_dispatched: 10,
        quantity_received: 10,
        variant_name: 'Tablón Tornillo 2x8x10',
        canonical_key: 'tablon:2:8:10'
      }
    ]
  };

  beforeEach(() => {
    transfersServiceMock = {
      getTransfer: vi.fn().mockReturnValue(of(mockTransfer)),
      receiveTransfer: vi.fn().mockReturnValue(of({ ...mockTransfer, status: 'recibida' }))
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
        ReceiveTransferStore,
        { provide: TransfersService, useValue: transfersServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock },
        { provide: Router, useValue: routerMock }
      ]
    });

    store = TestBed.inject(ReceiveTransferStore);
  });

  it('debe inicializar las líneas con quantity_received igual a quantity_dispatched y canConfirm en true', () => {
    store.loadTransfer('trf-123');

    expect(store.lines().length).toBe(1);
    const line = store.lines()[0];
    expect(line.quantity_received).toBe(10);
    expect(line.difference_reason).toBeNull();
    expect(store.hasDifferences()).toBe(false);
    expect(store.canConfirm()).toBe(true);
  });

  it('debe bloquear canConfirm si hay faltantes y falta motivo u observación', () => {
    store.loadTransfer('trf-123');

    // Reducir cantidad recibida a 8 (faltan 2)
    store.updateQuantityReceived('line-1', 8);
    expect(store.hasDifferences()).toBe(true);

    // Sin motivo ni observación -> false
    expect(store.canConfirm()).toBe(false);

    // Solo con motivo pero sin observación -> false
    store.updateDifferenceReason('line-1', 'faltante');
    expect(store.canConfirm()).toBe(false);

    // Con observación vacía/espacios -> false
    store.updateDifferenceObservation('line-1', '   ');
    expect(store.canConfirm()).toBe(false);

    // Con motivo y observación válida -> true
    store.updateDifferenceObservation('line-1', 'Se cayeron del camión durante el traslado');
    expect(store.canConfirm()).toBe(true);
  });

  it('debe permitir motivo "danado" con observación obligatoria', () => {
    store.loadTransfer('trf-123');
    store.updateQuantityReceived('line-1', 9);
    store.updateDifferenceReason('line-1', 'danado');
    store.updateDifferenceObservation('line-1', 'Una pieza llegó partida por la mitad');

    expect(store.canConfirm()).toBe(true);
  });

  it('debe limpiar discrepancias si la cantidad recibida vuelve a ser igual a la despachada', () => {
    store.loadTransfer('trf-123');
    store.updateQuantityReceived('line-1', 7);
    store.updateDifferenceReason('line-1', 'faltante');
    store.updateDifferenceObservation('line-1', 'Faltan 3');

    // Restaurar a 10
    store.updateQuantityReceived('line-1', 10);
    expect(store.hasDifferences()).toBe(false);
    const line = store.lines()[0];
    expect(line.difference_reason).toBeNull();
    expect(line.difference_observation).toBe('');
    expect(store.canConfirm()).toBe(true);
  });

  it('debe llamar a receiveTransfer con idempotencia y renovar clave al confirmar', () => {
    store.loadTransfer('trf-123');
    store.updateQuantityReceived('line-1', 8);
    store.updateDifferenceReason('line-1', 'faltante');
    store.updateDifferenceObservation('line-1', '2 piezas faltantes en descarga');

    store.confirmReceipt();

    expect(transfersServiceMock.receiveTransfer).toHaveBeenCalledWith(
      'trf-123',
      {
        lines: [
          {
            transfer_line_id: 'line-1',
            variant_id: 'var-1',
            quantity_received: 8,
            difference_reason: 'faltante',
            difference_observation: '2 piezas faltantes en descarga'
          }
        ]
      },
      'mock-idemp-key'
    );
    expect(idempotencyServiceMock.renewKey).toHaveBeenCalledWith('receive_transfer_trf-123');
    expect(store.isSuccess()).toBe(true);
  });
});
