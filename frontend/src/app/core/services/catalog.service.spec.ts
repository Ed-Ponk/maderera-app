import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { CatalogService } from './catalog.service';
import { ProductType, Variant } from '../models/catalog.models';

describe('CatalogService', () => {
  let service: CatalogService;
  let httpTesting: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        CatalogService,
        provideHttpClient(),
        provideHttpClientTesting()
      ]
    });
    service = TestBed.inject(CatalogService);
    httpTesting = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpTesting.verify();
  });

  it('listProductTypes llama a GET /api/v1/catalog/types', () => {
    const mockTypes: ProductType[] = [
      { id: 'tablon', name: 'Tablón', description: '', measure_profile: 'pie_tablar', price_unit: 'pie_tablar', is_active: true }
    ];

    service.listProductTypes().subscribe(types => {
      expect(types).toEqual(mockTypes);
    });

    const req = httpTesting.expectOne('/api/v1/catalog/types');
    expect(req.request.method).toBe('GET');
    req.flush(mockTypes);
  });

  it('listVariants incluye query params product_type_id y active_only', () => {
    const mockVariants: Variant[] = [];

    service.listVariants('tablon', undefined, true).subscribe(res => {
      expect(res).toEqual(mockVariants);
    });

    const req = httpTesting.expectOne(r => r.url === '/api/v1/catalog/variants' && r.params.get('product_type_id') === 'tablon' && r.params.get('active_only') === 'true');
    expect(req.request.method).toBe('GET');
    req.flush(mockVariants);
  });

  it('createVariant envía POST /api/v1/catalog/variants con payload correcto', () => {
    const payload = {
      product_id: 'prod-123',
      sku: 'SKU-TEST',
      attributes: { especie: 'tornillo', espesor: '2' }
    };

    service.createVariant(payload).subscribe();

    const req = httpTesting.expectOne('/api/v1/catalog/variants');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual(payload);
    req.flush({ id: 'var-123', ...payload });
  });

  it('setVariantPrice envía POST /api/v1/catalog/variants/{id}/prices', () => {
    service.setVariantPrice('var-123', 'wh-1', '8.5000').subscribe();

    const req = httpTesting.expectOne('/api/v1/catalog/variants/var-123/prices');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ warehouse_id: 'wh-1', price: '8.5000' });
    req.flush({ message: 'precio actualizado exitosamente' });
  });
});
