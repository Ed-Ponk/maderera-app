import { Component, EventEmitter, OnInit, Output, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { CatalogService } from '../../../../core/services/catalog.service';
import { ProductType, Variant } from '../../../../core/models/catalog.models';

export interface SelectedVariantPayload {
  id: string;
  name: string;
  canonical_key: string;
  sku?: string;
  attributes?: Record<string, any>;
  product_type_id?: string;
}

@Component({
  selector: 'app-transfer-variant-picker-modal',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div class="fixed inset-0 z-50 flex items-end sm:items-center justify-center bg-black/50 p-0 sm:p-4 backdrop-blur-sm">
      <div class="w-full max-w-lg bg-white rounded-t-2xl sm:rounded-2xl p-4 max-h-[85vh] flex flex-col shadow-xl">
        <div class="flex items-center justify-between pb-3 border-b border-gray-100">
          <h2 class="text-base font-bold text-gray-900">Seleccionar Madera para Transferencia</h2>
          <button (click)="close.emit()" class="text-gray-400 hover:text-gray-600 p-1 text-lg leading-none">✕</button>
        </div>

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
export class TransferVariantPickerModalComponent implements OnInit {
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

    this.catalogService.listVariants().subscribe({
      next: (vars) => {
        this.variants.set(vars.filter((v) => v.is_active));
        this.isLoading.set(false);
      },
      error: () => this.isLoading.set(false)
    });
  }

  onSearchInput(event: Event): void {
    const input = event.target as HTMLInputElement;
    this.searchTerm.set(input.value);
  }

  selectType(typeId: string | null): void {
    this.selectedTypeId.set(typeId);
  }

  filteredVariants(): Variant[] {
    const term = this.searchTerm().toLowerCase().trim();
    const typeId = this.selectedTypeId();

    return this.variants().filter((v) => {
      if (typeId && v.product_type_id !== typeId) {
        return false;
      }
      if (!term) return true;

      const keyMatch = v.canonical_key.toLowerCase().includes(term);
      const skuMatch = v.sku?.toLowerCase().includes(term);
      const nameMatch = this.formatVariantName(v).toLowerCase().includes(term);
      return keyMatch || skuMatch || nameMatch;
    });
  }

  formatVariantName(v: Variant): string {
    if (!v.attributes) return v.canonical_key;
    const parts: string[] = [];
    if (v.attributes['especie']) parts.push(String(v.attributes['especie']));
    if (v.attributes['tipo']) parts.push(String(v.attributes['tipo']));
    if (v.attributes['espesor']) parts.push(`${v.attributes['espesor']}"`);
    if (v.attributes['ancho']) parts.push(`${v.attributes['ancho']}"`);
    if (v.attributes['largo']) parts.push(`${v.attributes['largo']}'`);
    if (v.attributes['espesor_mm']) parts.push(`${v.attributes['espesor_mm']}mm`);
    return parts.length > 0 ? parts.join(' ') : v.canonical_key;
  }

  onPick(v: Variant): void {
    this.pick.emit({
      id: v.id,
      name: this.formatVariantName(v),
      canonical_key: v.canonical_key,
      sku: v.sku,
      attributes: v.attributes,
      product_type_id: v.product_type_id
    });
  }
}
