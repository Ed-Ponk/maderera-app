import type { Mocked } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter, ActivatedRoute } from '@angular/router';
import { of } from 'rxjs';
import { ReceivePageComponent } from './receive-page.component';
import { TransfersService } from '../../data-access/transfers.service';
import { AuthStore } from '../../../../core/state/auth.store';
import { IdempotencyService } from '../../../../core/services/idempotency.service';
import { ReceiveTransferStore } from '../../state/receive-transfer.store';

describe('ReceivePageComponent', () => {
  let component: ReceivePageComponent;
  let fixture: ComponentFixture<ReceivePageComponent>;
  let authStore: AuthStore;
  let transfersServiceMock: Mocked<Partial<TransfersService>>;

  beforeEach(() => {
    transfersServiceMock = {
      getTransfer: vi.fn().mockReturnValue(of({
        id: 'trf-1',
        dispatch_document_id: 'doc-1',
        origin_warehouse_id: 'wh-paita',
        destination_warehouse_id: 'wh-talara',
        status: 'despachada',
        dispatched_at: '2026-11-20T10:00:00Z',
        lines: [
          {
            id: 'l-1',
            transfer_id: 'trf-1',
            variant_id: 'v-1',
            quantity_dispatched: 10,
            quantity_received: 10,
            variant_name: 'Tablón Tornillo',
            canonical_key: 'tablon:2:8:10'
          }
        ]
      })),
      receiveTransfer: vi.fn().mockReturnValue(of({}))
    };

    TestBed.configureTestingModule({
      imports: [ReceivePageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        ReceiveTransferStore,
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: {
              paramMap: {
                get: (key: string) => (key === 'id' ? 'trf-1' : null)
              }
            }
          }
        },
        { provide: TransfersService, useValue: transfersServiceMock }
      ]
    });

    fixture = TestBed.createComponent(ReceivePageComponent);
    component = fixture.componentInstance;
    authStore = TestBed.inject(AuthStore);

    authStore.setActiveWarehouse({
      id: 'wh-talara',
      code: 'TAL',
      name: 'Sede Talara',
      address: 'Talara',
      is_main: false,
      is_active: true
    });

    fixture.detectChanges();
  });

  it('debe crearse y cargar los datos de la transferencia desde la ruta', () => {
    expect(component).toBeTruthy();
    expect(transfersServiceMock.getTransfer).toHaveBeenCalledWith('trf-1');
    expect(component.store.lines().length).toBe(1);
    expect(component.store.canConfirm()).toBe(true);
  });
});
