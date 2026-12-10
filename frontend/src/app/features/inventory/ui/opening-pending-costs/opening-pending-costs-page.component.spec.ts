import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { OpeningPendingCostsPageComponent } from './opening-pending-costs-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { IdempotencyService } from '../../data-access/idempotency.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('OpeningPendingCostsPageComponent', () => {
  let component: OpeningPendingCostsPageComponent;
  let fixture: ComponentFixture<OpeningPendingCostsPageComponent>;
  let authStore: AuthStore;
  let inventoryServiceMock: { getOpeningPendingCosts: Mock; completeLineCost: Mock };

  beforeEach(() => {
    inventoryServiceMock = {
      getOpeningPendingCosts: vi.fn().mockReturnValue(of({
        items: [
          {
            seq: 1,
            line_id: 'open-line-1',
            document_id: 'doc-open-1',
            warehouse_id: 'wh-1',
            variant_id: 'v-1',
            product_name: 'Pino Oregón 2x4',
            canonical_key: 'PIN-2X4',
            quantity: 80,
            created_at: '2026-11-20T10:00:00Z',
            created_by_user_id: 'u-1'
          }
        ],
        next_cursor: null
      })),
      completeLineCost: vi.fn().mockReturnValue(of({
        line_id: 'open-line-1',
        unit_cost: '16.0000',
        created_at: '2026-11-20T11:00:00Z'
      }))
    };

    TestBed.configureTestingModule({
      imports: [OpeningPendingCostsPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock }
      ]
    });

    fixture = TestBed.createComponent(OpeningPendingCostsPageComponent);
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

  it('debe crearse y consultar aperturas sin costo', () => {
    expect(component).toBeTruthy();
    expect(inventoryServiceMock.getOpeningPendingCosts).toHaveBeenCalledWith('wh-1', undefined, 50);
    expect(component.store.items().length).toBe(1);
  });

  it('permite abrir el input de costo y completarlo', () => {
    component.openCostInput('open-line-1');
    expect(component.activeLineId()).toBe('open-line-1');

    component.unitCostInput = '16.00';
    component.submitCost('open-line-1');

    expect(inventoryServiceMock.completeLineCost).toHaveBeenCalledWith('open-line-1', '16.00', expect.any(String));
    expect(component.activeLineId()).toBeNull();
  });
});
