import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { KardexPageComponent } from './kardex-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { IdempotencyService } from '../../data-access/idempotency.service';
import { CatalogService } from '../../../../core/services/catalog.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('KardexPageComponent', () => {
  let component: KardexPageComponent;
  let fixture: ComponentFixture<KardexPageComponent>;
  let authStore: AuthStore;
  let inventoryServiceMock: { getKardex: Mock; registerReversal: Mock };

  beforeEach(() => {
    inventoryServiceMock = {
      getKardex: vi.fn().mockReturnValue(of([
        {
          seq: 1,
          document_id: 'doc-100',
          document_type: 'ingress',
          movement_type: 'ingress',
          reason_code: 'compra_proveedor',
          quantity_delta: 20,
          resulting_stock: 20,
          created_at: '2026-03-20T10:00:00Z'
        },
        {
          seq: 2,
          document_id: 'doc-101',
          document_type: 'exit',
          movement_type: 'exit',
          reason_code: 'venta',
          quantity_delta: -5,
          resulting_stock: 15,
          created_at: '2026-03-20T11:00:00Z'
        }
      ])),
      registerReversal: vi.fn().mockReturnValue(of({
        document_id: 'rev-200',
        warehouse_id: 'wh-1',
        status: 'completed',
        created_at: '2026-03-20T12:00:00Z'
      }))
    };

    const catalogServiceMock = {
      listProductTypes: vi.fn().mockReturnValue(of([])),
      listVariants: vi.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      imports: [KardexPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(KardexPageComponent);
    component = fixture.componentInstance;
    authStore = TestBed.inject(AuthStore);

    authStore.setSession('fake-token', {
      id: 'u1',
      email: 'admin@test.com',
      fullName: 'Admin Test',
      role: 'administrativo',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });

    authStore.setActiveWarehouse({
      id: 'wh-1',
      code: 'PAITA',
      name: 'Sede Paita',
      address: 'Paita',
      is_main: true,
      is_active: true
    });

    fixture.detectChanges();
  });

  it('debe crearse correctamente e inicializar en estado vacío sin variante seleccionada', () => {
    expect(component).toBeTruthy();
    expect(component.kardexStore.selectedVariantId()).toBeNull();
  });

  it('debe cargar movimientos cuando se selecciona una variante', () => {
    component.onVariantPicked({
      id: 'v-10',
      sku: 'SKU-10',
      name: 'Tornillo 2x4',
      canonical_key: 'TOR-2X4'
    });
    fixture.detectChanges();

    expect(inventoryServiceMock.getKardex).toHaveBeenCalledWith('wh-1', 'v-10');
    expect(component.kardexStore.entries().length).toBe(2);

    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.textContent).toContain('Tornillo 2x4');
    expect(compiled.textContent).toContain('+20 pz');
    expect(compiled.textContent).toContain('-5 pz');
  });

  it('debe abrir y ejecutar reversión con modal RevertModalComponent', () => {
    component.onVariantPicked({
      id: 'v-10',
      sku: 'SKU-10',
      name: 'Tornillo 2x4',
      canonical_key: 'TOR-2X4'
    });
    fixture.detectChanges();

    component.openRevert('doc-100');
    expect(component.revertingDocumentId()).toBe('doc-100');

    component.onConfirmRevert({
      reasonCode: 'anulacion_error',
      observations: 'Error en digitación de cantidad'
    });

    expect(inventoryServiceMock.registerReversal).toHaveBeenCalledWith(
      {
        document_id: 'doc-100',
        reason_code: 'anulacion_error',
        observations: 'Error en digitación de cantidad'
      },
      expect.any(String)
    );
    expect(component.revertingDocumentId()).toBeNull();
  });
});
