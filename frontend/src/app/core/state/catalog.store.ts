import { Injectable, computed, inject, signal } from '@angular/core';
import { AttributeDefinition, Product, ProductType, Variant } from '../models/catalog.models';
import { CatalogService } from '../services/catalog.service';

@Injectable({
  providedIn: 'root'
})
export class CatalogStore {
  private readonly catalogService = inject(CatalogService);

  readonly productTypes = signal<ProductType[]>([]);
  readonly selectedType = signal<ProductType | null>(null);
  readonly products = signal<Product[]>([]);
  readonly variants = signal<Variant[]>([]);
  readonly attributeDefinitions = signal<AttributeDefinition[]>([]);
  readonly searchTerm = signal<string>('');
  readonly loading = signal<boolean>(false);
  readonly error = signal<string | null>(null);

  // Variantes filtradas por término de búsqueda (coincide con SKU, especie, calidad o cualquier valor de atributo)
  readonly filteredVariants = computed(() => {
    const term = this.searchTerm().trim().toLowerCase();
    const list = this.variants();
    if (!term) {
      return list;
    }

    return list.filter(v => {
      if (v.sku && v.sku.toLowerCase().includes(term)) {
        return true;
      }
      if (v.attributes) {
        for (const key of Object.keys(v.attributes)) {
          const valStr = String(v.attributes[key] ?? '').toLowerCase();
          if (valStr.includes(term)) {
            return true;
          }
        }
      }
      return false;
    });
  });

  setSearchTerm(term: string): void {
    this.searchTerm.set(term);
  }

  loadInitialData(): void {
    this.loading.set(true);
    this.error.set(null);

    this.catalogService.listProductTypes().subscribe({
      next: types => {
        this.productTypes.set(types);
        if (types.length > 0 && !this.selectedType()) {
          this.selectProductType(types[0]);
        } else {
          this.loading.set(false);
        }
      },
      error: err => {
        this.loading.set(false);
        this.error.set(err?.error?.error?.message ?? 'Error cargando catálogo');
      }
    });
  }

  selectProductType(type: ProductType): void {
    this.selectedType.set(type);
    this.loading.set(true);
    this.error.set(null);

    // Cargar definiciones de atributos, productos y variantes del tipo seleccionado
    this.catalogService.listAttributeDefinitions(type.id).subscribe({
      next: defs => this.attributeDefinitions.set(defs),
      error: () => {}
    });

    this.catalogService.listProducts(type.id).subscribe({
      next: prods => this.products.set(prods),
      error: () => {}
    });

    this.catalogService.listVariants(type.id).subscribe({
      next: variants => {
        this.variants.set(variants);
        this.loading.set(false);
      },
      error: err => {
        this.loading.set(false);
        this.error.set(err?.error?.error?.message ?? 'Error cargando variantes');
      }
    });
  }

  addVariant(variant: Variant): void {
    this.variants.update(list => [variant, ...list]);
  }

  updateVariant(variant: Variant): void {
    this.variants.update(list => list.map(v => (v.id === variant.id ? variant : v)));
  }

  refreshVariants(): void {
    const current = this.selectedType();
    if (!current) return;
    this.catalogService.listVariants(current.id).subscribe({
      next: variants => this.variants.set(variants),
      error: () => {}
    });
  }
}
