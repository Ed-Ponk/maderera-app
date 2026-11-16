import { Component, OnDestroy, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Subject, Subscription } from 'rxjs';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { CatalogStore } from '../../../../core/state/catalog.store';
import { AuthStore } from '../../../../core/state/auth.store';
import { ProductType, Variant } from '../../../../core/models/catalog.models';
import { VariantFormModalComponent } from '../variant-form/variant-form-modal.component';
import { PriceModalComponent } from '../price-modal/price-modal.component';

@Component({
  selector: 'app-catalog-list',
  standalone: true,
  imports: [CommonModule, VariantFormModalComponent, PriceModalComponent],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Top Mobile Navigation Header -->
      <header class="sticky top-0 z-40 bg-white border-b border-gray-200 px-4 py-3 shadow-sm">
        <div class="flex items-center justify-between mb-3">
          <h1 class="text-lg font-black tracking-tight text-gray-900">Catálogo de Productos</h1>
          @if (canManageCatalog) {
            <button (click)="openCreateModal()"
              class="flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-amber-700 text-white text-xs font-bold hover:bg-amber-800 shadow-sm active:scale-95 transition-all">
              <span class="text-base leading-none">+</span> Nueva Variante
            </button>
          }
        </div>

        <!-- Buscador con Debounce de 300 ms optimizado para celular -->
        <div class="relative">
          <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-gray-400">
            🔍
          </span>
          <input
            type="text"
            [value]="catalogStore.searchTerm()"
            (input)="onSearchInput($event)"
            placeholder="Buscar por SKU, madera, medidas..."
            class="w-full pl-9 pr-9 py-2 rounded-xl bg-gray-100 border-none text-sm text-gray-900 placeholder-gray-400 focus:bg-white focus:ring-2 focus:ring-amber-600 focus:outline-none transition-all"
          />
          @if (catalogStore.searchTerm()) {
            <button (click)="clearSearch()" class="absolute inset-y-0 right-0 pr-3 flex items-center text-gray-400 hover:text-gray-600">
              ✕
            </button>
          }
        </div>

        <!-- Pestañas de Categorías (Tablón, Triplay, etc.) -->
        <div class="flex gap-2 overflow-x-auto pt-3 pb-1 no-scrollbar text-xs font-semibold">
          @for (type of catalogStore.productTypes(); track type.id) {
            <button
              (click)="catalogStore.selectProductType(type)"
              [class.bg-amber-700]="catalogStore.selectedType()?.id === type.id"
              [class.text-white]="catalogStore.selectedType()?.id === type.id"
              [class.bg-gray-100]="catalogStore.selectedType()?.id !== type.id"
              [class.text-gray-700]="catalogStore.selectedType()?.id !== type.id"
              class="px-4 py-1.5 rounded-full whitespace-nowrap active:scale-95 transition-all"
            >
              {{ type.name }}
            </button>
          }
        </div>
      </header>

      <!-- Contenedor Principal (Mobile-First 375px) -->
      <main class="max-w-md mx-auto p-4 space-y-3">
        <!-- Estado de Carga / Error -->
        @if (catalogStore.loading()) {
          <div class="py-12 text-center text-sm text-gray-500 font-medium">
            Cargando catálogo de productos...
          </div>
        } @else if (catalogStore.error()) {
          <div class="rounded-2xl bg-red-50 p-4 border border-red-200 text-xs text-red-700 font-medium">
            {{ catalogStore.error() }}
          </div>
        } @else if (catalogStore.filteredVariants().length === 0) {
          <div class="py-12 text-center text-gray-400 text-sm">
            No se encontraron variantes disponibles para esta búsqueda.
          </div>
        } @else {
          <!-- Tarjetas de Variantes -->
          @for (variant of catalogStore.filteredVariants(); track variant.id) {
            <div class="rounded-2xl bg-white border border-gray-100 p-4 shadow-sm hover:shadow-md transition-all space-y-3">
              <!-- Fila Superior: SKU y Estado -->
              <div class="flex items-center justify-between">
                <span class="font-mono text-xs font-bold text-gray-900 bg-gray-100 px-2 py-0.5 rounded-md">
                  {{ variant.sku }}
                </span>
                <span [class]="variant.is_active ? 'bg-emerald-50 text-emerald-700 border-emerald-200' : 'bg-gray-100 text-gray-600 border-gray-200'"
                  class="text-[10px] uppercase tracking-wider font-extrabold px-2 py-0.5 rounded-full border">
                  {{ variant.is_active ? 'Activo' : 'Inactivo' }}
                </span>
              </div>

              <!-- Atributos Físicos de la Variante -->
              <div class="flex flex-wrap gap-1.5 text-xs">
                @for (attrKey of getAttributeKeys(variant); track attrKey) {
                  <span class="inline-flex items-center px-2 py-1 rounded-lg bg-amber-50 text-amber-900 font-medium text-xs">
                    <span class="text-amber-600/80 mr-1 capitalize">{{ attrKey }}:</span>
                    <strong class="capitalize">{{ variant.attributes[attrKey] }}</strong>
                  </span>
                }
              </div>

              <!-- Volumen Nominal Derivado (solo tablón/madera aserrada) -->
              @if (variant.nominal_volume) {
                <div class="flex items-center justify-between rounded-xl bg-gray-50 px-3 py-1.5 text-xs text-gray-600 font-medium">
                  <span>Cubicación por pieza:</span>
                  <span class="font-bold text-gray-900">
                    {{ variant.nominal_volume.board_feet }} pt
                    <span class="text-gray-400 font-normal">({{ variant.nominal_volume.cubic_meters }} m³)</span>
                  </span>
                </div>
              }

              <!-- Precios Vigentes por Sede (Oculto para Encargado de Almacén) -->
              @if (!isWarehouseKeeper && variant.prices && variant.prices.length > 0) {
                <div class="border-t border-gray-100 pt-2 space-y-1">
                  <div class="text-[10px] font-bold uppercase tracking-wider text-gray-400">Precios de Venta</div>
                  <div class="grid grid-cols-2 gap-2">
                    @for (p of variant.prices; track p.warehouse_id) {
                      <div class="rounded-xl border border-gray-200 p-2 text-center bg-gray-50/50">
                        <span class="block text-[10px] font-bold text-gray-500 uppercase">{{ p.warehouse_code }}</span>
                        <span class="block text-sm font-extrabold text-emerald-700">S/ {{ p.price }}</span>
                        <span class="block text-[9px] text-gray-400 font-medium">/ {{ p.price_unit }}</span>
                      </div>
                    }
                  </div>
                </div>
              }

              <!-- Acciones Administrativas (Dueño y Administrativo) -->
              @if (canManageCatalog) {
                <div class="pt-2 flex items-center justify-end gap-2 border-t border-gray-50">
                  <button (click)="openEditModal(variant)"
                    class="px-3 py-1 text-xs font-semibold text-gray-600 hover:text-gray-900 rounded-lg hover:bg-gray-100 transition-colors">
                    Editar
                  </button>
                  <button (click)="openPriceModal(variant)"
                    class="px-3 py-1 text-xs font-bold text-amber-800 bg-amber-50 hover:bg-amber-100 rounded-lg transition-colors">
                    Fijar Precio
                  </button>
                </div>
              }
            </div>
          }
        }
      </main>

      <!-- Modales -->
      @if (showVariantModal) {
        <app-variant-form-modal
          [products]="catalogStore.products()"
          [attributeDefinitions]="catalogStore.attributeDefinitions()"
          [editingVariant]="selectedVariantForEdit"
          (close)="closeVariantModal()"
          (saved)="onVariantSaved($event)"
        />
      }

      @if (showPriceModal && selectedVariantForPrice) {
        <app-price-modal
          [variant]="selectedVariantForPrice"
          [warehouses]="authStore.availableWarehouses()"
          [priceUnit]="catalogStore.selectedType()?.price_unit ?? 'pie_tablar'"
          [initialWarehouseId]="authStore.activeWarehouse()?.id"
          (close)="closePriceModal()"
          (saved)="onPriceSaved()"
        />
      }
    </div>
  `,
  styles: [`
    .no-scrollbar::-webkit-scrollbar { display: none; }
    .no-scrollbar { -ms-overflow-style: none; scrollbar-width: none; }
  `]
})
export class CatalogListComponent implements OnInit, OnDestroy {
  readonly catalogStore = inject(CatalogStore);
  readonly authStore = inject(AuthStore);

  showVariantModal = false;
  showPriceModal = false;
  selectedVariantForEdit: Variant | null = null;
  selectedVariantForPrice: Variant | null = null;

  private readonly searchSubject = new Subject<string>();
  private searchSubscription?: Subscription;

  get canManageCatalog(): boolean {
    const role = this.authStore.role();
    return role === 'dueño' || role === 'administrativo';
  }

  get isWarehouseKeeper(): boolean {
    return this.authStore.role() === 'encargado_almacen';
  }

  ngOnInit(): void {
    this.catalogStore.loadInitialData();

    // Debounce de 300 ms sobre la búsqueda de texto en móvil
    this.searchSubscription = this.searchSubject
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(term => {
        this.catalogStore.setSearchTerm(term);
      });
  }

  ngOnDestroy(): void {
    this.searchSubscription?.unsubscribe();
  }

  onSearchInput(event: Event): void {
    const val = (event.target as HTMLInputElement).value;
    this.searchSubject.next(val);
  }

  clearSearch(): void {
    this.searchSubject.next('');
    this.catalogStore.setSearchTerm('');
  }

  getAttributeKeys(variant: Variant): string[] {
    if (!variant.attributes) return [];
    return Object.keys(variant.attributes);
  }

  openCreateModal(): void {
    this.selectedVariantForEdit = null;
    this.showVariantModal = true;
  }

  openEditModal(v: Variant): void {
    this.selectedVariantForEdit = v;
    this.showVariantModal = true;
  }

  closeVariantModal(): void {
    this.showVariantModal = false;
    this.selectedVariantForEdit = null;
  }

  onVariantSaved(v: Variant): void {
    this.closeVariantModal();
    this.catalogStore.refreshVariants();
  }

  openPriceModal(v: Variant): void {
    this.selectedVariantForPrice = v;
    this.showPriceModal = true;
  }

  closePriceModal(): void {
    this.showPriceModal = false;
    this.selectedVariantForPrice = null;
  }

  onPriceSaved(): void {
    this.closePriceModal();
    this.catalogStore.refreshVariants();
  }
}
