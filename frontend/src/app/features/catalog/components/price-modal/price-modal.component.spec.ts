import type { Mocked } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { PriceModalComponent } from './price-modal.component';
import { CatalogService } from '../../../../core/services/catalog.service';
import { Variant } from '../../../../core/models/catalog.models';
import { Warehouse } from '../../../../core/models/warehouse.models';

describe('PriceModalComponent', () => {
  let component: PriceModalComponent;
  let fixture: ComponentFixture<PriceModalComponent>;
  let catalogServiceMock: Mocked<Partial<CatalogService>>;

  const mockVariant: Variant = {
    id: 'var-1',
    product_id: 'p1',
    product_type_id: 'tablon',
    sku: 'TAB-TOR-2X8X10',
    attributes: { especie: 'tornillo' },
    canonical_key: 'key',
    is_active: true,
    prices: [
      { warehouse_id: 'wh-1', warehouse_code: 'PAITA', price: '8.5000', price_unit: 'pie_tablar' }
    ]
  };

  const mockWarehouses: Warehouse[] = [
    { id: 'wh-1', code: 'PAITA', name: 'Paita', address: '', is_main: true, is_active: true },
    { id: 'wh-2', code: 'CHICLAYO', name: 'Chiclayo', address: '', is_main: false, is_active: true }
  ];

  beforeEach(() => {
    catalogServiceMock = {
      setVariantPrice: vi.fn().mockReturnValue(of({ message: 'precio actualizado exitosamente' }))
    };

    TestBed.configureTestingModule({
      imports: [PriceModalComponent],
      providers: [
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(PriceModalComponent);
    component = fixture.componentInstance;
    component.variant = mockVariant;
    component.warehouses = mockWarehouses;
    component.priceUnit = 'pie_tablar';
    fixture.detectChanges();
  });

  it('inicializa el formulario con la primera sede y su precio vigente', () => {
    expect(component.form.get('warehouse_id')?.value).toBe('wh-1');
    expect(component.form.get('price')?.value).toBe('8.5000');
    expect(component.unitLabel).toBe('pie tablar');
  });

  it('invalida el formulario si el precio es cero o negativo', () => {
    component.form.patchValue({ price: '0' });
    expect(component.form.invalid).toBe(true);

    component.form.patchValue({ price: '-5.00' });
    expect(component.form.invalid).toBe(true);

    component.form.patchValue({ price: '9.25' });
    expect(component.form.valid).toBe(true);
  });

  it('envía precio al servicio y emite evento saved', () => {
    const savedSpy = vi.spyOn(component.saved, 'emit');

    component.form.patchValue({
      warehouse_id: 'wh-2',
      price: '9.5000'
    });

    component.onSubmit();

    expect(catalogServiceMock.setVariantPrice).toHaveBeenCalledWith('var-1', 'wh-2', '9.5000');
    expect(savedSpy).toHaveBeenCalledWith({
      variantId: 'var-1',
      warehouseId: 'wh-2',
      price: '9.5000'
    });
  });
});
