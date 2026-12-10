import type { Mocked } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { PendingReceiptsPageComponent } from './pending-receipts-page.component';
import { TransfersService } from '../../data-access/transfers.service';
import { AuthStore } from '../../../../core/state/auth.store';
import { IdempotencyService } from '../../../../core/services/idempotency.service';
import { PendingTransfersStore } from '../../state/pending-transfers.store';

describe('PendingReceiptsPageComponent', () => {
  let component: PendingReceiptsPageComponent;
  let fixture: ComponentFixture<PendingReceiptsPageComponent>;
  let authStore: AuthStore;
  let transfersServiceMock: Mocked<Partial<TransfersService>>;

  beforeEach(() => {
    transfersServiceMock = {
      getTransfers: vi.fn().mockReturnValue(of([])),
      cancelTransfer: vi.fn().mockReturnValue(of({}))
    };

    TestBed.configureTestingModule({
      imports: [PendingReceiptsPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        PendingTransfersStore,
        provideRouter([]),
        { provide: TransfersService, useValue: transfersServiceMock }
      ]
    });

    fixture = TestBed.createComponent(PendingReceiptsPageComponent);
    component = fixture.componentInstance;
    authStore = TestBed.inject(AuthStore);

    authStore.setActiveWarehouse({
      id: 'wh-1',
      code: 'PAI',
      name: 'Sede Paita',
      address: 'Paita',
      is_main: true,
      is_active: true
    });

    fixture.detectChanges();
  });

  it('debe crearse y llamar a loadTransfers al inicializarse', () => {
    expect(component).toBeTruthy();
    expect(transfersServiceMock.getTransfers).toHaveBeenCalled();
  });

  it('debe validar permisos de creación de transferencia por rol', () => {
    authStore.setSession('token', {
      id: 'u1',
      fullName: 'Ventas 1',
      role: 'ventas',
      email: 'v@test.com',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });
    expect(component.canCreateTransfer()).toBe(false);

    authStore.setSession('token', {
      id: 'u2',
      fullName: 'Encargado 1',
      role: 'encargado_almacen',
      email: 'e@test.com',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });
    expect(component.canCreateTransfer()).toBe(true);
  });
});
