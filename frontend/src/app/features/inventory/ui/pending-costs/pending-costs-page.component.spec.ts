import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { PendingCostsPageComponent } from './pending-costs-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { IdempotencyService } from '../../data-access/idempotency.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('PendingCostsPageComponent', () => {
  let component: PendingCostsPageComponent;
  let fixture: ComponentFixture<PendingCostsPageComponent>;
  let authStore: AuthStore;
  let inventoryServiceMock: { getPendingCosts: Mock; completeLineCost: Mock };

  beforeEach(() => {
    inventoryServiceMock = {
      getPendingCosts: vi.fn().mockReturnValue(of({
        items: [
          {
            seq: 1,
            line_id: 'line-1',
            document_id: 'doc-10',
            warehouse_id: 'wh-1',
            variant_id: 'v-1',
            product_name: 'Pino Oregón 2x4',
            canonical_key: 'PIN-2X4',
            quantity: 50,
            supplier: 'Maderera del Norte',
            created_at: '2026-03-20T10:00:00Z',
            created_by_user_id: 'u-1'
          }
        ],
        next_cursor: null
      })),
      completeLineCost: vi.fn().mockReturnValue(of({
        line_id: 'line-1',
        unit_cost: '14.5000',
        created_at: '2026-03-20T11:00:00Z'
      }))
    };

    TestBed.configureTestingModule({
      imports: [PendingCostsPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock }
      ]
    });

    fixture = TestBed.createComponent(PendingCostsPageComponent);
    component = fixture.componentInstance;
    authStore = TestBed.inject(AuthStore);

    authStore.setSession('fake-token', {
      id: 'u1',
      email: 'owner@test.com',
      fullName: 'Owner Test',
      role: 'dueño',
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

  it('debe crearse y cargar la lista de partidas sin costo', () => {
    expect(component).toBeTruthy();
    expect(inventoryServiceMock.getPendingCosts).toHaveBeenCalledWith('wh-1', undefined, 50);
    expect(component.store.items().length).toBe(1);

    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.textContent).toContain('Pino Oregón 2x4');
    expect(compiled.textContent).toContain('50 piezas');
  });

  it('debe validar estrictamente unit_cost con regex antes de permitir envío', () => {
    component.startCostInput('line-1');

    component.unitCostInput = '-5';
    expect(component.isUnitCostValid()).toBe(false);

    component.unitCostInput = '1e3';
    expect(component.isUnitCostValid()).toBe(false);

    component.unitCostInput = '1/2';
    expect(component.isUnitCostValid()).toBe(false);

    component.unitCostInput = '.5';
    expect(component.isUnitCostValid()).toBe(false);

    component.unitCostInput = '12.50';
    expect(component.isUnitCostValid()).toBe(true);

    component.unitCostInput = '12.1234';
    expect(component.isUnitCostValid()).toBe(true);
  });

  it('debe completar el costo llamando a completeLineCost y remover el item de la lista', () => {
    component.startCostInput('line-1');
    component.unitCostInput = '14.50';

    component.submitCost('line-1');

    expect(inventoryServiceMock.completeLineCost).toHaveBeenCalledWith('line-1', '14.50', expect.any(String));
    expect(component.store.items().length).toBe(0);
    expect(component.activeLineId()).toBeNull();
  });
});
