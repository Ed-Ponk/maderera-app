import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { AdjustmentStore } from './adjustment.store';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';

describe('AdjustmentStore', () => {
  let store: AdjustmentStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let authStore: AuthStore;

  beforeEach(() => {
    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('adj-idemp-key')
    };

    inventoryServiceMock = {
      registerAdjustment: vi.fn().mockReturnValue(of({ document_id: 'doc-adj', warehouse_id: 'wh-1', status: 'completed', created_at: '' }))
    };

    TestBed.configureTestingModule({
      providers: [
        AdjustmentStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(AdjustmentStore);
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

  it('exige observación y al menos una línea con delta distinto de cero', () => {
    expect(store.isFormValid()).toBe(false);

    store.addLine('var-1', -4);
    expect(store.isFormValid()).toBe(false); // Falta observación

    store.setObservations('Conteo físico semestral: merma por humedad');
    expect(store.isFormValid()).toBe(true);

    store.submitAdjustment();
    expect(inventoryServiceMock.registerAdjustment).toHaveBeenCalledWith(
      expect.objectContaining({
        observations: 'Conteo físico semestral: merma por humedad',
        lines: [{ variant_id: 'var-1', quantity_delta: -4 }]
      }),
      'adj-idemp-key'
    );
  });
});
