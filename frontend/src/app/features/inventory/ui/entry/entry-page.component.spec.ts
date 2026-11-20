import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { EntryPageComponent } from './entry-page.component';
import { InventoryService } from '../../data-access/inventory.service';
import { IdempotencyService } from '../../data-access/idempotency.service';
import { CatalogService } from '../../../../core/services/catalog.service';
import { AuthStore } from '../../../../core/state/auth.store';

describe('EntryPageComponent', () => {
  let component: EntryPageComponent;
  let fixture: ComponentFixture<EntryPageComponent>;
  let authStore: AuthStore;

  beforeEach(() => {
    const inventoryServiceMock = {
      registerIngress: jest.fn().mockReturnValue(of({ document_id: 'doc-1', warehouse_id: 'wh-1', status: 'completed', created_at: '' }))
    };

    const catalogServiceMock = {
      listProductTypes: jest.fn().mockReturnValue(of([])),
      listVariants: jest.fn().mockReturnValue(of([]))
    };

    TestBed.configureTestingModule({
      imports: [EntryPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        provideRouter([]),
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(EntryPageComponent);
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
    expect(component.entryStore.lines().length).toBe(0);
  });
});
