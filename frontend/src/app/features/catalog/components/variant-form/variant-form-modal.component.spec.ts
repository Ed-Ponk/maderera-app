import type { Mocked } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { VariantFormModalComponent } from './variant-form-modal.component';
import { CatalogService } from '../../../../core/services/catalog.service';
import { AttributeDefinition, Product, Variant } from '../../../../core/models/catalog.models';

describe('VariantFormModalComponent', () => {
  let component: VariantFormModalComponent;
  let fixture: ComponentFixture<VariantFormModalComponent>;
  let catalogServiceMock: Mocked<Partial<CatalogService>>;

  const mockProducts: Product[] = [
    { id: 'prod-1', product_type_id: 'tablon', code: 'PROD-TABLON', name: 'Madera Aserrada Tablería', description: '', is_active: true }
  ];

  const mockDefs: AttributeDefinition[] = [
    { id: 'd1', product_type_id: 'tablon', attribute_code: 'especie', name: 'Especie', data_type: 'texto', is_required: true, options: [], display_order: 1 },
    { id: 'd2', product_type_id: 'tablon', attribute_code: 'calidad', name: 'Calidad', data_type: 'enum', is_required: true, options: ['comercial', 'selecta'], display_order: 2 },
    { id: 'd3', product_type_id: 'tablon', attribute_code: 'espesor', name: 'Espesor', data_type: 'numero', canonical_unit: 'in', is_required: true, options: [], display_order: 3 }
  ];

  beforeEach(() => {
    catalogServiceMock = {
      createVariant: vi.fn().mockReturnValue(of({ id: 'new-var-1' } as Variant)),
      updateVariant: vi.fn().mockReturnValue(of({ id: 'edit-var-1' } as Variant))
    };

    TestBed.configureTestingModule({
      imports: [VariantFormModalComponent],
      providers: [
        { provide: CatalogService, useValue: catalogServiceMock }
      ]
    });

    fixture = TestBed.createComponent(VariantFormModalComponent);
    component = fixture.componentInstance;
    component.products = mockProducts;
    component.attributeDefinitions = mockDefs;
    fixture.detectChanges();
  });

  it('construye dinámicamente los controles del formulario según attributeDefinitions', () => {
    const attrGroup = component.form.get('attributes');
    expect(attrGroup?.get('especie')).toBeTruthy();
    expect(attrGroup?.get('calidad')).toBeTruthy();
    expect(attrGroup?.get('espesor')).toBeTruthy();
  });

  it('invalida el formulario cuando faltan campos requeridos', () => {
    expect(component.form.invalid).toBe(true);

    component.form.patchValue({
      product_id: 'prod-1',
      attributes: {
        especie: 'Tornillo',
        calidad: 'comercial',
        espesor: 2
      }
    });

    expect(component.form.valid).toBe(true);
  });

  it('envía datos a createVariant y emite evento saved', () => {
    const savedSpy = vi.spyOn(component.saved, 'emit');

    component.form.patchValue({
      product_id: 'prod-1',
      sku: 'TAB-TOR-2',
      attributes: {
        especie: 'Tornillo',
        calidad: 'comercial',
        espesor: 2
      }
    });

    component.onSubmit();

    expect(catalogServiceMock.createVariant).toHaveBeenCalledWith({
      product_id: 'prod-1',
      sku: 'TAB-TOR-2',
      attributes: {
        especie: 'Tornillo',
        calidad: 'comercial',
        espesor: 2
      }
    });
    expect(savedSpy).toHaveBeenCalled();
  });
});
