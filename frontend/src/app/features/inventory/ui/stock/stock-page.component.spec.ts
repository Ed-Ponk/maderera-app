import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { StockPageComponent } from './stock-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('StockPageComponent', () => {
  let component: StockPageComponent;
  let fixture: ComponentFixture<StockPageComponent>;
  let authStore: AuthStore;

  beforeEach(() => {
    const inventoryServiceMock = {
      getStock: jest.fn().mockReturnValue(of([])),
      getConsolidatedStock: jest.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      imports: [StockPageComponent],
      providers: [
        AuthStore,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock }
      ]
    });

    fixture = TestBed.createComponent(StockPageComponent);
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

  it('debe crearse correctamente e inicializar en vista de sede', () => {
    expect(component).toBeTruthy();
    expect(component.stockStore.viewMode()).toBe('warehouse');
  });
});
