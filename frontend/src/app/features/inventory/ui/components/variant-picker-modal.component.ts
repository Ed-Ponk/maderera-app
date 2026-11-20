import { Component, EventEmitter, OnInit, Output, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { CatalogService } from '../../../../core/services/catalog.service';
import { ProductType, Variant } from '../../../../core/models/catalog.models';

export interface SelectedVariantPayload {
  id: string;
  name: string;
  canonical_key: string;
  sku?: string;
  product_type_id?: string;
  attributes?: Record<string, any>;
}

@Component({
  selector: 'app-variant-picker-modal',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div class="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-sm">
      <div class="w-full max-w-lg bg-white rounded-t-2xl sm:rounded-2xl p-4 max-h-[85vh] flex flex-col shadow-xl">
        <div class="flex items-center justify-between pb-3 border-b border-gray-100">
          <h2 class="text-base font-bold text-gray-900">Seleccionar Variante de Madera</h2>
          <button (click)="close.emit()" class="text-gray-400 hover:text-gray-600 p-1 text-lg leading-none">✕</button>
        </div>

        <!-- Buscador Rápido -->
        <div class="pt-3">
          <input
            type="text"
            [value]="searchTerm()"
            (input)="onSearchInput($event)"
            placeholder="Buscar por madera, medida, clave..."
            class="w-full px-3 py-2 text-sm bg-gray-100 rounded-xl border-none focus:ring-2 focus:ring-amber-600 focus:bg-white focus:outline-none"
            autofocus
          />
        </div>

        <!-- Chips de Tipo de Producto -->
        <div class="flex gap-2 overflow-x-auto py-2 text-xs no-scrollbar">
          <button
            (click)="selectType(null)"
            [class.bg-amber-700]="selectedTypeId() === null"
            [class.text-white]="selectedTypeId() === null"
            [class.bg-gray-100]="selectedTypeId() !== null"
            class="px-3 py-1 rounded-full whitespace-nowrap font-medium"
          >
            Todos
          </button>
          @for (t of productTypes(); track t.id) {
            <button
              (click)="selectType(t.id)"
              [class.bg-amber-700]="selectedTypeId() === t.id"
              [class.text-white]="selectedTypeId() === t.id"
              [class.bg-gray-100]="selectedTypeId() !== t.id"
              class="px-3 py-1 rounded-full whitespace-nowrap font-medium"
            >
              {{ t.name }}
            </button>
          }
        </div>

        <!-- Lista de Resultados (1 a 3 toques) -->
        <div class="flex-1 overflow-y-auto divide-y divide-gray-100 my-2">
          @if (isLoading()) {
            <div class="py-8 text-center text-xs text-gray-400">Cargando variantes...</div>
          } @else if (filteredVariants().length === 0) {
            <div class="py-8 text-center text-xs text-gray-400">No se encontraron variantes coincidentes.</div>
          } @else {
            @for (v of filteredVariants(); track v.id) {
              <div
                (click)="onPick(v)"
                class="py-2.5 px-2 hover:bg-amber-50 cursor-pointer rounded-lg transition-colors flex items-center justify-between"
              >
                <div>
                  <div class="text-sm font-semibold text-gray-900">{{ formatVariantName(v) }}</div>
                  <div class="text-xs text-gray-500 font-mono">{{ v.canonical_key }}</div>
                </div>
                <button class="px-2.5 py-1 text-xs bg-amber-100 text-amber-900 font-bold rounded-lg hover:bg-amber-200">
                  Elegir
                </button>
              </div>
            }
          }
        </div>
      </div>
    </div>
  `
})
export class VariantPickerModalComponent implements OnInit {
  private readonly catalogService = inject(CatalogService);

  @Output() pick = new EventEmitter<SelectedVariantPayload>();
  @Output() close = new EventEmitter<void>();

  readonly productTypes = signal<ProductType[]>([]);
  readonly variants = signal<Variant[]>([]);
  readonly selectedTypeId = signal<string | null>(null);
  readonly searchTerm = signal<string>('');
  readonly isLoading = signal<boolean>(false);

  ngOnInit(): void {
    this.isLoading.set(true);
    this.catalogService.listProductTypes().subscribe({
      next: (types) => this.productTypes.set(types),
      error: () => {}
    });

    this.catalogService.listVariants(undefined, undefined, true).subscribe({
      next: (vars) => {
        this.variants.set(vars);
        this.isLoading.set(false);
      },
      error: () => this.isLoading.set(false)
    });
  }

  selectType(typeId: string | null): void {
    this.selectedTypeId.set(typeId);
  }

  onSearchInput(event: Event): void {
    const val = (event.target as HTMLInputElement).value;
    this.searchTerm.set(val);
  }

  filteredVariants(): Variant[] {
    const term = this.searchTerm().trim().toLowerCase();
    const typeId = this.selectedTypeId();

    return this.variants().filter((v) => {
      if (typeId && v.product_type_id !== typeId) return false;
      if (!term) return true;
      const keyMatch = v.canonical_key?.toLowerCase().includes(term);
      const skuMatch = v.sku?.toLowerCase().includes(term);
      const attrMatch = v.attributes ? Object.values(v.attributes).some((val) => String(val).toLowerCase().includes(term)) : false;
      return keyMatch || skuMatch || attrMatch;
    });
  }

  formatVariantName(v: Variant): string {
    if (v.sku) return v.sku;
    if (v.attributes && typeof v.attributes === 'object') {
      const parts = Object.values(v.attributes).filter(Boolean);
      if (parts.length > 0) return parts.join(' ');
    }
    return v.canonical_key;
  }

  onPick(v: Variant): void {
    this.pick.emit({
      id: v.id,
      name: this.formatVariantName(v),
      canonical_key: v.canonical_key,
      sku: v.sku,
      product_type_id: v.product_type_id,
      attributes: v.attributes
    });
  }
}
