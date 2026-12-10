import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { UnregularizedPageComponent } from './unregularized-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('UnregularizedPageComponent', () => {
  let component: UnregularizedPageComponent;
  let fixture: ComponentFixture<UnregularizedPageComponent>;
  let authStore: AuthStore;
  let inventoryServiceMock: { getUnregularizedStock: Mock };

  beforeEach(() => {
    inventoryServiceMock = {
      getUnregularizedStock: vi.fn().mockReturnValue(of({
        items: [
          {
            warehouse_id: 'wh-1',
            warehouse_name: 'Sede Paita',
            variant_id: 'v-10',
            product_name: 'Cedro 2x4',
            canonical_key: 'CED-2X4',
            current_stock: -8,
            last_exit_date: '2026-03-20T10:00:00Z',
            last_observations: 'Salida de emergencia para cliente VIP'
          }
        ]
      }))
    };

    TestBed.configureTestingModule({
      imports: [UnregularizedPageComponent],
      providers: [
        AuthStore,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock }
      ]
    });

    fixture = TestBed.createComponent(UnregularizedPageComponent);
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

  it('debe crearse y cargar las partidas con stock negativo', () => {
    expect(component).toBeTruthy();
    expect(inventoryServiceMock.getUnregularizedStock).toHaveBeenCalledWith('wh-1');
    expect(component.store.items().length).toBe(1);

    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.textContent).toContain('Cedro 2x4');
    expect(compiled.textContent).toContain('-8 piezas');
    expect(compiled.textContent).toContain('Salida de emergencia para cliente VIP');
  });

  it('debe mostrar estado de almacén regularizado si no hay saldos negativos', () => {
    inventoryServiceMock.getUnregularizedStock.mockReturnValue(of({ items: [] }));
    component.store.loadUnregularized();
    fixture.detectChanges();

    expect(component.store.items().length).toBe(0);
    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.textContent).toContain('¡Almacén Regularizado!');
  });
});
