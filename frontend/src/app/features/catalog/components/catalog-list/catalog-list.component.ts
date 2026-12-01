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
    <!-- Page Header -->
    <div class="page-header">
      <div class="page-header-text">
        <h1 class="page-title">Catálogo de Productos</h1>
        <p class="page-subtitle">Administra las variantes, especificaciones y precios del inventario.</p>
      </div>
      @if (canManageCatalog) {
        <button class="btn btn-primary" (click)="openCreateModal()">
          <span aria-hidden="true">+</span> Nueva Variante
        </button>
      }
    </div>

    <!-- Search & Filters Bar -->
    <div class="filter-bar">
      <div class="search-wrapper">
        <span class="search-icon" aria-hidden="true">🔍</span>
        <input
          type="text"
          [value]="catalogStore.searchTerm()"
          (input)="onSearchInput($event)"
          placeholder="Buscar por SKU, madera, medidas..."
          class="search-input"
          aria-label="Buscar variantes"
        />
        @if (catalogStore.searchTerm()) {
          <button class="search-clear" (click)="clearSearch()" aria-label="Limpiar búsqueda">
            ✕
          </button>
        }
      </div>

      <!-- Category Tabs -->
      <div class="category-tabs no-scrollbar">
        @for (type of catalogStore.productTypes(); track type.id) {
          <button
            class="tab-btn"
            [class.tab-active]="catalogStore.selectedType()?.id === type.id"
            (click)="catalogStore.selectProductType(type)"
          >
            {{ type.name }}
          </button>
        }
      </div>
    </div>

    <!-- Content States -->
    @if (catalogStore.loading()) {
      <div class="state-container">
        <div class="state-spinner"></div>
        <p class="state-text">Cargando catálogo de productos...</p>
      </div>
    } @else if (catalogStore.error()) {
      <div class="state-container state-error">
        <span class="state-icon" aria-hidden="true">⚠️</span>
        <p class="state-text">{{ catalogStore.error() }}</p>
        <button class="btn btn-outline-sm" (click)="catalogStore.loadInitialData()">Reintentar</button>
      </div>
    } @else if (catalogStore.filteredVariants().length === 0) {
      <div class="state-container state-empty">
        <span class="state-icon" aria-hidden="true">📋</span>
        <h3 class="state-title">Sin resultados</h3>
        <p class="state-text">
          @if (catalogStore.searchTerm()) {
            No se encontraron variantes para "{{ catalogStore.searchTerm() }}".
          } @else {
            No hay variantes registradas en esta categoría.
          }
        </p>
        @if (catalogStore.searchTerm()) {
          <button class="btn btn-outline-sm" (click)="clearSearch()">Limpiar búsqueda</button>
        } @else if (canManageCatalog) {
          <button class="btn btn-primary-sm" (click)="openCreateModal()">+ Crear primera variante</button>
        }
      </div>
    } @else {
      <!-- Results count -->
      <div class="results-info">
        <span>{{ catalogStore.filteredVariants().length }} variante{{ catalogStore.filteredVariants().length !== 1 ? 's' : '' }}</span>
      </div>

      <!-- Desktop Table (hidden on mobile) -->
      <div class="table-wrapper">
        <table class="data-table">
          <thead>
            <tr>
              <th>SKU</th>
              <th>Especificaciones</th>
              <th>Cubicación</th>
              @if (!isWarehouseKeeper) {
                <th>Precios</th>
              }
              <th class="col-status">Estado</th>
              @if (canManageCatalog) {
                <th class="col-actions">Acciones</th>
              }
            </tr>
          </thead>
          <tbody>
            @for (variant of catalogStore.filteredVariants(); track variant.id) {
              <tr>
                <td>
                  <code class="sku-code">{{ variant.sku }}</code>
                </td>
                <td>
                  <div class="attr-tags">
                    @for (attrKey of getAttributeKeys(variant); track attrKey) {
                      <span class="attr-tag">
                        <span class="attr-label">{{ attrKey }}:</span> {{ variant.attributes[attrKey] }}
                      </span>
                    }
                  </div>
                </td>
                <td>
                  @if (variant.nominal_volume) {
                    <span class="volume-text">
                      {{ variant.nominal_volume.board_feet }} pt
                      <span class="volume-secondary">({{ variant.nominal_volume.cubic_meters }} m³)</span>
                    </span>
                  } @else {
                    <span class="text-muted">—</span>
                  }
                </td>
                @if (!isWarehouseKeeper) {
                  <td>
                    @if (variant.prices && variant.prices.length > 0) {
                      <div class="price-list">
                        @for (p of variant.prices; track p.warehouse_id) {
                          <div class="price-item">
                            <span class="price-wh">{{ p.warehouse_code }}</span>
                            <span class="price-val">S/ {{ p.price }}</span>
                            <span class="price-unit">/ {{ p.price_unit === 'plancha' ? 'plancha' : 'pt' }}</span>
                          </div>
                        }
                      </div>
                    } @else {
                      <span class="text-muted">Sin precio</span>
                    }
                  </td>
                }
                <td class="col-status">
                  <span class="status-badge" [class.status-active]="variant.is_active" [class.status-inactive]="!variant.is_active">
                    {{ variant.is_active ? 'Activo' : 'Inactivo' }}
                  </span>
                </td>
                @if (canManageCatalog) {
                  <td class="col-actions">
                    <div class="action-btns">
                      <button class="btn-table" (click)="openEditModal(variant)">Editar</button>
                      <button class="btn-table btn-table-primary" (click)="openPriceModal(variant)">Precio</button>
                    </div>
                  </td>
                }
              </tr>
            }
          </tbody>
        </table>
      </div>

      <!-- Mobile Cards (hidden on desktop) -->
      <div class="cards-list">
        @for (variant of catalogStore.filteredVariants(); track variant.id) {
          <div class="variant-card">
            <div class="card-top">
              <code class="sku-code">{{ variant.sku }}</code>
              <span class="status-badge" [class.status-active]="variant.is_active" [class.status-inactive]="!variant.is_active">
                {{ variant.is_active ? 'Activo' : 'Inactivo' }}
              </span>
            </div>

            <div class="attr-tags">
              @for (attrKey of getAttributeKeys(variant); track attrKey) {
                <span class="attr-tag">
                  <span class="attr-label">{{ attrKey }}:</span> {{ variant.attributes[attrKey] }}
                </span>
              }
            </div>

            @if (variant.nominal_volume) {
              <div class="card-volume">
                <span class="card-volume-label">Cubicación por pieza:</span>
                <span class="card-volume-value">
                  {{ variant.nominal_volume.board_feet }} pt
                  <span class="volume-secondary">({{ variant.nominal_volume.cubic_meters }} m³)</span>
                </span>
              </div>
            }

            @if (!isWarehouseKeeper && variant.prices && variant.prices.length > 0) {
              <div class="card-prices">
                <span class="card-section-label">Precios de Venta</span>
                <div class="card-price-grid">
                  @for (p of variant.prices; track p.warehouse_id) {
                    <div class="card-price-item">
                      <span class="price-wh">{{ p.warehouse_code }}</span>
                      <span class="price-val">S/ {{ p.price }}</span>
                      <span class="price-unit">/ {{ p.price_unit === 'plancha' ? 'plancha' : 'pt' }}</span>
                    </div>
                  }
                </div>
              </div>
            }

            @if (canManageCatalog) {
              <div class="card-actions">
                <button class="btn-table" (click)="openEditModal(variant)">Editar</button>
                <button class="btn-table btn-table-primary" (click)="openPriceModal(variant)">Fijar Precio</button>
              </div>
            }
          </div>
        }
      </div>
    }

    <!-- Modals -->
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
  `,
  styles: [`
    /* ---- Page Header ---- */
    .page-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: flex-start;
      gap: var(--space-4);
      margin-bottom: var(--space-5);
    }
    .page-title {
      font-size: var(--font-xl);
      font-weight: 700;
      color: var(--text-primary);
      margin: 0;
    }
    .page-subtitle {
      font-size: var(--font-base);
      color: var(--text-tertiary);
      margin: var(--space-1) 0 0 0;
    }

    /* ---- Buttons ---- */
    .btn {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      font-weight: 600;
      border-radius: var(--radius-lg);
      cursor: pointer;
      transition: all var(--transition-fast);
      border: none;
      white-space: nowrap;
    }
    .btn-primary {
      height: 40px;
      padding: 0 var(--space-4);
      background: var(--primary-500);
      color: var(--white);
      font-size: var(--font-base);
    }
    .btn-primary:hover { background: #1d4ed8; }
    .btn-outline-sm, .btn-primary-sm {
      height: 36px;
      padding: 0 var(--space-4);
      font-size: var(--font-sm);
    }
    .btn-outline-sm {
      background: var(--white);
      color: var(--text-secondary);
      border: 1px solid var(--border-medium);
    }
    .btn-outline-sm:hover { background: var(--gray-50); }
    .btn-primary-sm {
      background: var(--primary-500);
      color: var(--white);
    }
    .btn-primary-sm:hover { background: #1d4ed8; }

    /* ---- Filter Bar ---- */
    .filter-bar {
      background: var(--surface-card);
      border: 1px solid var(--border-light);
      border-radius: var(--radius-xl);
      padding: var(--space-4);
      margin-bottom: var(--space-5);
      box-shadow: var(--shadow-xs);
    }

    .search-wrapper {
      position: relative;
      margin-bottom: var(--space-3);
    }
    .search-icon {
      position: absolute;
      left: var(--space-3);
      top: 50%;
      transform: translateY(-50%);
      font-size: var(--font-base);
      pointer-events: none;
    }
    .search-input {
      width: 100%;
      height: 44px;
      padding: 0 2.5rem 0 2.5rem;
      border: 1px solid var(--border-light);
      border-radius: var(--radius-lg);
      background: var(--gray-50);
      font-size: var(--font-base);
      color: var(--text-primary);
      outline: none;
      transition: all var(--transition-fast);
    }
    .search-input::placeholder { color: var(--text-muted); }
    .search-input:focus {
      border-color: var(--primary-500);
      background: var(--white);
      box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.12);
    }
    .search-clear {
      position: absolute;
      right: var(--space-3);
      top: 50%;
      transform: translateY(-50%);
      background: none;
      border: none;
      color: var(--text-muted);
      cursor: pointer;
      font-size: var(--font-base);
      padding: var(--space-1);
    }
    .search-clear:hover { color: var(--text-secondary); }

    /* Category Tabs */
    .category-tabs {
      display: flex;
      gap: var(--space-2);
      overflow-x: auto;
      padding-bottom: 2px;
    }
    .tab-btn {
      padding: 6px 14px;
      border-radius: var(--radius-full);
      font-size: var(--font-sm);
      font-weight: 600;
      white-space: nowrap;
      background: var(--gray-100);
      color: var(--text-secondary);
      border: 1px solid transparent;
      cursor: pointer;
      transition: all var(--transition-fast);
    }
    .tab-btn:hover { background: var(--gray-200); }
    .tab-btn.tab-active {
      background: var(--primary-500);
      color: var(--white);
      border-color: var(--primary-500);
    }

    /* ---- State Containers ---- */
    .state-container {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      padding: 3rem var(--space-4);
      text-align: center;
      gap: var(--space-3);
    }
    .state-spinner {
      width: 32px;
      height: 32px;
      border: 3px solid var(--gray-200);
      border-top-color: var(--primary-500);
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }
    .state-icon { font-size: 2rem; }
    .state-title {
      font-size: var(--font-lg);
      font-weight: 600;
      color: var(--text-primary);
      margin: 0;
    }
    .state-text {
      font-size: var(--font-base);
      color: var(--text-tertiary);
      margin: 0;
      max-width: 360px;
    }
    .state-error {
      background: var(--danger-50);
      border: 1px solid var(--danger-100);
      border-radius: var(--radius-xl);
    }
    .state-empty {
      background: var(--surface-card);
      border: 2px dashed var(--border-light);
      border-radius: var(--radius-xl);
    }

    /* ---- Results info ---- */
    .results-info {
      font-size: var(--font-sm);
      color: var(--text-tertiary);
      margin-bottom: var(--space-3);
      font-weight: 500;
    }

    /* ---- Data Table (desktop) ---- */
    .table-wrapper {
      display: none;
      background: var(--surface-card);
      border: 1px solid var(--border-light);
      border-radius: var(--radius-xl);
      overflow: hidden;
      box-shadow: var(--shadow-xs);
    }
    .data-table {
      width: 100%;
      border-collapse: collapse;
      font-size: var(--font-base);
    }
    .data-table thead {
      background: var(--gray-50);
      border-bottom: 1px solid var(--border-light);
    }
    .data-table th {
      text-align: left;
      padding: 10px 16px;
      font-size: var(--font-xs);
      font-weight: 600;
      color: var(--text-tertiary);
      text-transform: uppercase;
      letter-spacing: 0.04em;
      white-space: nowrap;
    }
    .data-table td {
      padding: 12px 16px;
      border-bottom: 1px solid var(--gray-100);
      vertical-align: middle;
      color: var(--text-primary);
    }
    .data-table tbody tr:last-child td { border-bottom: none; }
    .data-table tbody tr:hover { background: var(--surface-hover); }
    .col-status { text-align: center; }
    .col-actions { text-align: right; }

    /* ---- Shared element styles ---- */
    .sku-code {
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      font-size: var(--font-sm);
      font-weight: 600;
      color: var(--text-primary);
      background: var(--gray-100);
      padding: 2px 8px;
      border-radius: var(--radius-sm);
    }
    .attr-tags {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-1);
    }
    .attr-tag {
      display: inline-flex;
      align-items: center;
      gap: 3px;
      padding: 2px 8px;
      border-radius: var(--radius-sm);
      background: var(--primary-50);
      color: var(--primary-700);
      font-size: var(--font-xs);
      font-weight: 500;
    }
    .attr-label {
      color: var(--primary-400);
      text-transform: capitalize;
    }
    .volume-text { font-size: var(--font-sm); font-weight: 600; }
    .volume-secondary { color: var(--text-muted); font-weight: 400; }
    .text-muted { color: var(--text-muted); }

    .status-badge {
      display: inline-block;
      font-size: 0.6875rem;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      padding: 2px 8px;
      border-radius: var(--radius-full);
      border: 1px solid;
    }
    .status-active {
      background: var(--success-50);
      color: var(--success-700);
      border-color: var(--success-100);
    }
    .status-inactive {
      background: var(--gray-100);
      color: var(--gray-500);
      border-color: var(--gray-200);
    }

    .price-list {
      display: flex;
      flex-direction: column;
      gap: 2px;
    }
    .price-item {
      display: flex;
      align-items: baseline;
      gap: var(--space-1);
      font-size: var(--font-sm);
    }
    .price-wh {
      font-size: var(--font-xs);
      font-weight: 600;
      color: var(--text-tertiary);
      text-transform: uppercase;
    }
    .price-val {
      font-weight: 700;
      color: var(--success-700);
    }
    .price-unit {
      font-size: var(--font-xs);
      color: var(--text-muted);
    }

    .action-btns {
      display: flex;
      gap: var(--space-2);
      justify-content: flex-end;
    }
    .btn-table {
      padding: 4px 12px;
      font-size: var(--font-sm);
      font-weight: 500;
      border-radius: var(--radius-md);
      background: var(--gray-100);
      color: var(--text-secondary);
      border: 1px solid var(--border-light);
      cursor: pointer;
      transition: all var(--transition-fast);
    }
    .btn-table:hover { background: var(--gray-200); }
    .btn-table-primary {
      background: var(--primary-50);
      color: var(--primary-600);
      border-color: var(--primary-200);
    }
    .btn-table-primary:hover { background: var(--primary-100); }

    /* ---- Mobile Cards ---- */
    .cards-list {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
    }
    .variant-card {
      background: var(--surface-card);
      border: 1px solid var(--border-light);
      border-radius: var(--radius-xl);
      padding: var(--space-4);
      box-shadow: var(--shadow-xs);
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
    }
    .card-top {
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
    .card-volume {
      display: flex;
      align-items: center;
      justify-content: space-between;
      background: var(--gray-50);
      padding: var(--space-2) var(--space-3);
      border-radius: var(--radius-lg);
      font-size: var(--font-sm);
    }
    .card-volume-label { color: var(--text-tertiary); }
    .card-volume-value { font-weight: 700; color: var(--text-primary); }
    .card-prices {
      border-top: 1px solid var(--gray-100);
      padding-top: var(--space-3);
    }
    .card-section-label {
      display: block;
      font-size: var(--font-xs);
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--text-muted);
      margin-bottom: var(--space-2);
    }
    .card-price-grid {
      display: grid;
      grid-template-columns: repeat(2, 1fr);
      gap: var(--space-2);
    }
    .card-price-item {
      text-align: center;
      border: 1px solid var(--border-light);
      border-radius: var(--radius-lg);
      padding: var(--space-2);
      background: var(--gray-50);
    }
    .card-price-item .price-wh { display: block; }
    .card-price-item .price-val { display: block; font-size: var(--font-base); }
    .card-price-item .price-unit { display: block; }
    .card-actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
      border-top: 1px solid var(--gray-100);
      padding-top: var(--space-3);
    }

    /* ---- Responsive breakpoints ---- */
    @media (min-width: 768px) {
      .page-title { font-size: var(--font-2xl); }
      .table-wrapper { display: block; }
      .cards-list { display: none; }
    }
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
