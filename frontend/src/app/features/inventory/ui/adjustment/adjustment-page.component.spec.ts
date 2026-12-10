import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { AdjustmentPageComponent } from './adjustment-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { IdempotencyService } from '../../data-access/idempotency.service';
import { CatalogService } from '../../../../core/services/catalog.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('AdjustmentPageComponent', () => {
  let component: AdjustmentPageComponent;
  let fixture: ComponentFixture<AdjustmentPageComponent>;
  let authStore: AuthStore;
  let inventoryServiceMock: { registerAdjustment: Mock };

  beforeEach(() => {
    inventoryServiceMock = {
      registerAdjustment: vi.fn().mockReturnValue(of({
        document_id: 'doc-adj-1',
        warehouse_id: 'wh-1',
        status: 'completed',
        created_at: ''
      }))
    };

    const catalogServiceMock = {
      listProductTypes: vi.fn().mockReturnValue(of([])),
      listVariants: vi.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      imports: [AdjustmentPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(AdjustmentPageComponent);
    component = fixture.componentInstance;
    authStore = TestBed.inject(AuthStore);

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

  it('debe crearse correctamente e inicializar sin líneas', () => {
    expect(component).toBeTruthy();
    expect(component.adjustmentStore.lines().length).toBe(0);
    expect(component.adjustmentStore.isFormValid()).toBe(false);
  });

  it('debe validar que las observaciones son obligatorias para el ajuste', () => {
    component.adjustmentStore.addLine('v1', 5, 10, 'Tornillo 2x4', 'TOR-2X4');
    component.adjustmentStore.setObservations('');
    fixture.detectChanges();

    expect(component.adjustmentStore.isFormValid()).toBe(false);

    component.adjustmentStore.setObservations('Ajuste por conteo físico mensual');
    fixture.detectChanges();

    expect(component.adjustmentStore.isFormValid()).toBe(true);
  });

  it('debe alternar signo positivo y negativo con toggleSign', () => {
    component.adjustmentStore.addLine('v1', 5, 10, 'Tornillo 2x4', 'TOR-2X4');
    expect(component.adjustmentStore.lines()[0].quantity_delta).toBe(5);

    component.toggleSign(0, 5);
    expect(component.adjustmentStore.lines()[0].quantity_delta).toBe(-5);

    component.toggleSign(0, -5);
    expect(component.adjustmentStore.lines()[0].quantity_delta).toBe(5);
  });

  it('debe abrir modal al invocar openPicker y añadir línea al seleccionar', () => {
    component.openPicker();
    expect(component.showPicker()).toBe(true);

    component.onVariantPicked({
      id: 'v-2',
      sku: 'SKU-2',
      name: 'Roble 1x4',
      canonical_key: 'ROB-1X4'
    });

    expect(component.showPicker()).toBe(false);
    expect(component.adjustmentStore.lines().length).toBe(1);
    expect(component.adjustmentStore.lines()[0].variant_id).toBe('v-2');
  });

  it('debe enviar el ajuste a través de submitAdjustment', () => {
    component.adjustmentStore.addLine('v1', 3, 10, 'Tornillo 2x4', 'TOR-2X4');
    component.adjustmentStore.setObservations('Conteo de almacén');
    fixture.detectChanges();

    component.adjustmentStore.submitAdjustment();

    expect(inventoryServiceMock.registerAdjustment).toHaveBeenCalledWith(
      expect.objectContaining({
        warehouse_id: 'wh-1',
        reason_code: 'conteo_fisico',
        observations: 'Conteo de almacén'
      }),
      expect.any(String)
    );
    expect(component.adjustmentStore.status()).toBe('success');
  });
});
