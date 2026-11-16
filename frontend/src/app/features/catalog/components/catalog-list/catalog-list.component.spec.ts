import { ComponentFixture, TestBed, fakeAsync, tick } from '@angular/core/testing';
import { of } from 'rxjs';
import { CatalogListComponent } from './catalog-list.component';
import { CatalogStore } from '../../../../core/state/catalog.store';
import { AuthStore } from '../../../../core/state/auth.store';
import { CatalogService } from '../../../../core/services/catalog.service';
import { ProductType, Variant } from '../../../../core/models/catalog.models';

describe('CatalogListComponent', () => {
  let component: CatalogListComponent;
  let fixture: ComponentFixture<CatalogListComponent>;
  let catalogStore: CatalogStore;
  let authStore: AuthStore;

  const mockTypes: ProductType[] = [
    { id: 'tablon', name: 'Tablón', description: '', measure_profile: 'pie_tablar', price_unit: 'pie_tablar', is_active: true }
  ];

  const mockVariants: Variant[] = [
    {
      id: 'var-1',
      product_id: 'p1',
      product_type_id: 'tablon',
      sku: 'TAB-TOR-2X8X10',
      attributes: { especie: 'tornillo', calidad: 'comercial', espesor: '2', ancho: '8', largo: '10' },
      canonical_key: 'key-tornillo',
      is_active: true,
      nominal_volume: { board_feet: '13.33', cubic_meters: '0.0315' },
      prices: [
        { warehouse_id: 'wh-1', warehouse_code: 'PAITA', price: '8.5000', price_unit: 'pie_tablar' }
      ]
    }
  ];

  beforeEach(() => {
    const catalogServiceMock = {
      listProductTypes: jest.fn().mockReturnValue(of(mockTypes)),
      listAttributeDefinitions: jest.fn().mockReturnValue(of([])),
      listProducts: jest.fn().mockReturnValue(of([])),
      listVariants: jest.fn().mockReturnValue(of(mockVariants))
    };

    TestBed.configureTestingModule({
      imports: [CatalogListComponent],
      providers: [
        CatalogStore,
        AuthStore,
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    catalogStore = TestBed.inject(CatalogStore);
    authStore = TestBed.inject(AuthStore);

    // Configurar sesión de Dueño por defecto
    authStore.setSession('token', {
      id: 'u1',
      email: 'dueno@sjt.pe',
      fullName: 'Dueño',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: []
    });

    fixture = TestBed.createComponent(CatalogListComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('renderiza la lista de variantes y el volumen nominal', () => {
    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.textContent).toContain('TAB-TOR-2X8X10');
    expect(compiled.textContent).toContain('13.33 pt');
    expect(compiled.textContent).toContain('0.0315 m³');
    expect(compiled.textContent).toContain('S/ 8.5000');
  });

  it('aplica debounceTime de 300ms sobre el input de búsqueda táctil en celular', fakeAsync(() => {
    const spy = jest.spyOn(catalogStore, 'setSearchTerm');

    // Simular escritura rápida de usuario en el input móvil
    component.onSearchInput({ target: { value: 't' } } as any);
    component.onSearchInput({ target: { value: 'to' } } as any);
    component.onSearchInput({ target: { value: 'tornillo' } } as any);

    // Antes de los 300 ms no se debe haber emitido la actualización al store
    tick(150);
    expect(spy).not.toHaveBeenCalled();

    // Cumplidos los 300 ms, se emite una única vez con el valor final
    tick(150);
    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy).toHaveBeenCalledWith('tornillo');
  }));

  it('oculta estrictamente los precios cuando el usuario es encargado_almacen', () => {
    authStore.setSession('token', {
      id: 'u2',
      email: 'encargado@sjt.pe',
      fullName: 'Encargado Patio',
      role: 'encargado_almacen',
      mustChangePassword: false,
      warehouses: []
    });
    fixture.detectChanges();

    const compiled = fixture.nativeElement as HTMLElement;
    expect(compiled.textContent).not.toContain('Precios de Venta');
    expect(compiled.textContent).not.toContain('S/ 8.5000');
    expect(component.canManageCatalog).toBe(false);
  });
});
