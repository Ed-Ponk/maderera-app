import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { ExitPageComponent } from './exit-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { IdempotencyService } from '../../data-access/idempotency.service';
import { CatalogService } from '../../../../core/services/catalog.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('ExitPageComponent', () => {
  let component: ExitPageComponent;
  let fixture: ComponentFixture<ExitPageComponent>;
  let authStore: AuthStore;

  beforeEach(() => {
    const inventoryServiceMock = {
      registerExit: jest.fn().mockReturnValue(of({ document_id: 'doc-exit-1', warehouse_id: 'wh-1', status: 'completed', created_at: '' }))
    };

    const catalogServiceMock = {
      listProductTypes: jest.fn().mockReturnValue(of([])),
      listVariants: jest.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      imports: [ExitPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(ExitPageComponent);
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
    expect(component.exitStore.lines().length).toBe(0);
  });

  it('debe bloquear al encargado de almacén y mostrar advertencia si el stock proyectado es negativo', () => {
    authStore.setSession('fake-token', {
      id: 'u1',
      email: 'encargado@test.com',
      fullName: 'Encargado Test',
      role: 'encargado_almacen',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });

    // Add a line with current_stock = 5, quantity = 10 -> projected = -5
    component.exitStore.addLine('v1', 10, 5, 'Tornillo 2x4', 'TOR-2X4');
    fixture.detectChanges();

    expect(component.exitStore.isBlockedByNegativeStockRole()).toBe(true);
    expect(component.exitStore.isFormValid()).toBe(false);

    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.textContent).toContain('Salida sin stock bloqueada');
  });

  it('debe permitir la salida sin stock al dueño si incluye observaciones obligatorias', () => {
    authStore.setSession('fake-token', {
      id: 'u2',
      email: 'owner@test.com',
      fullName: 'Owner Test',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });

    component.exitStore.addLine('v1', 10, 5, 'Tornillo 2x4', 'TOR-2X4');
    component.exitStore.setObservations('');
    fixture.detectChanges();

    // Dueño needs observations when projected stock < 0
    expect(component.exitStore.isBlockedByNegativeStockRole()).toBe(false);
    expect(component.exitStore.isFormValid()).toBe(false);

    // Provide observation
    component.exitStore.setObservations('Despacho urgente autorizado por gerencia');
    fixture.detectChanges();
    expect(component.exitStore.isFormValid()).toBe(true);
  });

  it('debe abrir modal al invocar openPicker y añadir línea al seleccionar variante', () => {
    expect(component.showPicker()).toBe(false);
    component.openPicker();
    expect(component.showPicker()).toBe(true);

    component.onVariantPicked({
      id: 'v-99',
      sku: 'SKU-99',
      name: 'Cedro 1x6',
      canonical_key: 'CED-1X6'
    });

    expect(component.showPicker()).toBe(false);
    expect(component.exitStore.lines().length).toBe(1);
    expect(component.exitStore.lines()[0].variant_id).toBe('v-99');
  });
});
