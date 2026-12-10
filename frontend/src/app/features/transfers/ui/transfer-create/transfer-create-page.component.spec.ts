import type { Mocked } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { TransferCreatePageComponent } from './transfer-create-page.component';
import { TransfersService } from '../../data-access/transfers.service';
import { AuthStore } from '../../../../core/state/auth.store';
import { CatalogService } from '../../../../core/services/catalog.service';
import { IdempotencyService } from '../../../../core/services/idempotency.service';
import { TransferCreateStore } from '../../state/transfer-create.store';

describe('TransferCreatePageComponent', () => {
  let component: TransferCreatePageComponent;
  let fixture: ComponentFixture<TransferCreatePageComponent>;
  let authStore: AuthStore;
  let transfersServiceMock: Mocked<Partial<TransfersService>>;
  let catalogServiceMock: Mocked<Partial<CatalogService>>;

  beforeEach(() => {
    transfersServiceMock = {
      dispatchTransfer: vi.fn().mockReturnValue(of({}))
    };

    catalogServiceMock = {
      listProductTypes: vi.fn().mockReturnValue(of([])),
      listVariants: vi.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      imports: [TransferCreatePageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        TransferCreateStore,
        provideRouter([]),
        { provide: TransfersService, useValue: transfersServiceMock },
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(TransferCreatePageComponent);
    component = fixture.componentInstance;
    authStore = TestBed.inject(AuthStore);

    authStore.setWarehouses([
      {
        id: 'wh-1',
        code: 'PAI',
        name: 'Sede Paita',
        address: 'Paita',
        is_main: true,
        is_active: true
      },
      {
        id: 'wh-2',
        code: 'TAL',
        name: 'Sede Talara',
        address: 'Talara',
        is_main: false,
        is_active: true
      }
    ]);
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

  it('debe inicializarse y mostrar la sede origen activa', () => {
    expect(component).toBeTruthy();
    expect(component.store.originWarehouse()?.id).toBe('wh-1');
  });

  it('debe agregar variante seleccionada al store al cerrar picker', () => {
    component.onVariantPicked({
      id: 'v1',
      name: 'Tablón Tornillo',
      canonical_key: 'tablon:2:8:10'
    });

    expect(component.store.lines().length).toBe(1);
    expect(component.store.lines()[0].variant_id).toBe('v1');
    expect(component.showPicker()).toBe(false);
  });
});
