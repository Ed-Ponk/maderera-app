import { Injectable, computed, inject, signal } from '@angular/core';
import { InventoryService } from '../data-access/inventory.service';
import { ConsolidatedVariantStock, StockBalanceItem } from '../data-access/inventory.models';
import { AuthStore } from '../../../core/state/auth.store';

@Injectable()
export class StockStore {
  private readonly inventoryService = inject(InventoryService);
  readonly authStore = inject(AuthStore);

  readonly viewMode = signal<'warehouse' | 'consolidated'>('warehouse');
  readonly warehouseStock = signal<StockBalanceItem[]>([]);
  readonly consolidatedStock = signal<ConsolidatedVariantStock[]>([]);
  readonly searchTerm = signal<string>('');
  readonly status = signal<'idle' | 'loading' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);

  // Computado de existencias filtradas por búsqueda de texto
  readonly filteredWarehouseStock = computed(() => {
    const term = this.searchTerm().trim().toLowerCase();
    const items = this.warehouseStock();
    if (!term) return items;
    return items.filter(
      (item) =>
        item.variant_id.toLowerCase().includes(term) ||
        (item.product_name && item.product_name.toLowerCase().includes(term)) ||
        (item.canonical_key && item.canonical_key.toLowerCase().includes(term)) ||
        (item.sku && item.sku.toLowerCase().includes(term))
    );
  });

  readonly filteredConsolidatedStock = computed(() => {
    const term = this.searchTerm().trim().toLowerCase();
    const items = this.consolidatedStock();
    if (!term) return items;
    return items.filter(
      (item) =>
        item.variant_id.toLowerCase().includes(term) ||
        (item.product_name && item.product_name.toLowerCase().includes(term)) ||
        (item.canonical_key && item.canonical_key.toLowerCase().includes(term))
    );
  });

  readonly totalItemsCount = computed(() => {
    return this.viewMode() === 'warehouse'
      ? this.filteredWarehouseStock().length
      : this.filteredConsolidatedStock().length;
  });

  setViewMode(mode: 'warehouse' | 'consolidated'): void {
    this.viewMode.set(mode);
    if (mode === 'consolidated') {
      this.loadConsolidatedStock();
    } else {
      this.loadStockForActiveWarehouse();
    }
  }

  setSearchTerm(term: string): void {
    this.searchTerm.set(term);
  }

  loadStockForActiveWarehouse(): void {
    const wh = this.authStore.activeWarehouse();
    if (!wh) {
      this.warehouseStock.set([]);
      this.status.set('idle');
      return;
    }

    this.status.set('loading');
    this.errorMessage.set(null);

    this.inventoryService.getStock(wh.id).subscribe({
      next: (items) => {
        this.warehouseStock.set(items);
        this.status.set('success');
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando stock de sede.');
      }
    });
  }

  loadConsolidatedStock(): void {
    this.status.set('loading');
    this.errorMessage.set(null);

    this.inventoryService.getConsolidatedStock().subscribe({
      next: (items) => {
        this.consolidatedStock.set(items);
        this.status.set('success');
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando stock consolidado.');
      }
    });
  }
}
