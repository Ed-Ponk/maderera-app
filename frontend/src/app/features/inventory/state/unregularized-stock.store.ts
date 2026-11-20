import { Injectable, inject, signal } from '@angular/core';
import { InventoryService } from '../data-access/inventory.service';
import { UnregularizedStockItem } from '../data-access/inventory.models';
import { AuthStore } from '../../../core/state/auth.store';

@Injectable()
export class UnregularizedStockStore {
  private readonly inventoryService = inject(InventoryService);
  readonly authStore = inject(AuthStore);

  readonly items = signal<UnregularizedStockItem[]>([]);
  readonly status = signal<'idle' | 'loading' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);

  loadUnregularized(): void {
    const wh = this.authStore.activeWarehouse();

    this.status.set('loading');
    this.errorMessage.set(null);

    this.inventoryService.getUnregularizedStock(wh?.id).subscribe({
      next: (res) => {
        this.items.set(res.items);
        this.status.set('success');
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando stock no regularizado.');
      }
    });
  }
}
