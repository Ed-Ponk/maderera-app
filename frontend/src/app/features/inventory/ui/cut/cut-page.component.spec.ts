import type { Mocked } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { CutPageComponent } from './cut-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { CatalogService } from '../../../../core/services/catalog.service';
import { AuthStore } from '../../../../core/state/auth.store';
import { IdempotencyService } from '../../../../core/services/idempotency.service';
import { CutStore } from '../../state/cut.store';

describe('CutPageComponent', () => {
  let component: CutPageComponent;
  let fixture: ComponentFixture<CutPageComponent>;
  let authStore: AuthStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let catalogServiceMock: Mocked<Partial<CatalogService>>;

  beforeEach(() => {
    inventoryServiceMock = {
      getStock: vi.fn().mockReturnValue(of([
        {
          variant_id: 'v1',
          warehouse_id: 'wh-1',
          current_stock: 10,
          updated_at: '2026-11-20T00:00:00Z'
        }
      ])),
      registerCut: vi.fn().mockReturnValue(of({}))
    };

    catalogServiceMock = {
      listProductTypes: vi.fn().mockReturnValue(of([])),
      listVariants: vi.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      imports: [CutPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        CutStore,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(CutPageComponent);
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

  it('debe crearse correctamente', () => {
    expect(component).toBeTruthy();
  });

  it('debe seleccionar pieza original y cerrar modal', () => {
    component.onOriginalPicked({
      id: 'v1',
      name: 'Tablón Tornillo 2x8x10',
      canonical_key: 'tablon:tornillo:2:8:10',
      product_type_id: 'tablon',
      attributes: { espesor: 2, ancho: 8, largo: 10 }
    });

    expect(component.store.originalVariant()?.id).toBe('v1');
    expect(component.showOriginalPicker()).toBe(false);
  });

  it('debe agregar retazo creado rápidamente al listado de piezas del store', () => {
    component.onOriginalPicked({
      id: 'v1',
      name: 'Tablón Tornillo 2x8x10',
      canonical_key: 'tablon:tornillo:2:8:10',
      product_type_id: 'tablon',
      attributes: { espesor: 2, ancho: 8, largo: 10 }
    });

    component.onQuickVariantCreated({
      id: 'v-new',
      name: 'Tablón Tornillo 2x8x5',
      canonical_key: 'tablon:tornillo:2:8:5',
      product_type_id: 'tablon',
      attributes: { espesor: 2, ancho: 8, largo: 5 }
    });

    expect(component.store.pieces().length).toBe(1);
    expect(component.store.pieces()[0].variant.id).toBe('v-new');
    expect(component.showQuickModal()).toBe(false);
  });
});
