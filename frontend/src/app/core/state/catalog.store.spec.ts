import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { CatalogStore } from './catalog.store';
import { CatalogService } from '../services/catalog.service';
import { ProductType, Variant } from '../models/catalog.models';

describe('CatalogStore', () => {
  let store: CatalogStore;
  let catalogServiceMock: Mocked<Partial<CatalogService>>;

  const mockTypes: ProductType[] = [
    { id: 'tablon', name: 'Tablón', description: '', measure_profile: 'pie_tablar', price_unit: 'pie_tablar', is_active: true }
  ];

  const mockVariants: Variant[] = [
    {
      id: 'v1',
      product_id: 'p1',
      product_type_id: 'tablon',
      sku: 'TAB-TOR-2X8X10',
      attributes: { especie: 'tornillo', calidad: 'comercial', espesor: '2', ancho: '8', largo: '10' },
      canonical_key: 'key1',
      is_active: true,
      prices: []
    },
    {
      id: 'v2',
      product_id: 'p1',
      product_type_id: 'tablon',
      sku: 'TAB-CED-1X6X12',
      attributes: { especie: 'cedro', calidad: 'selecta', espesor: '1', ancho: '6', largo: '12' },
      canonical_key: 'key2',
      is_active: true,
      prices: []
    }
  ];

  beforeEach(() => {
    catalogServiceMock = {
      listProductTypes: vi.fn().mockReturnValue(of(mockTypes)),
      listAttributeDefinitions: vi.fn().mockReturnValue(of([])),
      listProducts: vi.fn().mockReturnValue(of([])),
      listVariants: vi.fn().mockReturnValue(of(mockVariants))
    };

    TestBed.configureTestingModule({
      providers: [
        CatalogStore,
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    store = TestBed.inject(CatalogStore);
  });

  it('inicializa con estado vacío', () => {
    expect(store.productTypes()).toEqual([]);
    expect(store.selectedType()).toBeNull();
    expect(store.variants()).toEqual([]);
    expect(store.searchTerm()).toBe('');
  });

  it('loadInitialData carga tipos y selecciona automáticamente el primero', () => {
    store.loadInitialData();

    expect(store.productTypes()).toEqual(mockTypes);
    expect(store.selectedType()).toEqual(mockTypes[0]);
    expect(store.variants()).toEqual(mockVariants);
  });

  it('filteredVariants filtra reactivamente por término de búsqueda en SKU y atributos', () => {
    store.loadInitialData();

    // Sin búsqueda -> todas
    expect(store.filteredVariants().length).toBe(2);

    // Búsqueda por SKU
    store.setSearchTerm('TOR');
    expect(store.filteredVariants().length).toBe(1);
    expect(store.filteredVariants()[0].sku).toBe('TAB-TOR-2X8X10');

    // Búsqueda por atributo (especie cedro)
    store.setSearchTerm('cedro');
    expect(store.filteredVariants().length).toBe(1);
    expect(store.filteredVariants()[0].attributes['especie']).toBe('cedro');

    // Búsqueda que no coincide
    store.setSearchTerm('caoba');
    expect(store.filteredVariants().length).toBe(0);
  });
});
