import { Injectable, inject, signal } from '@angular/core';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { PendingCostItem } from '../data-access/inventory.models';
import { AuthStore } from '../../../core/state/auth.store';

@Injectable()
export class PendingCostsStore {
  private readonly inventoryService = inject(InventoryService);
  private readonly idempotencyService = inject(IdempotencyService);
  readonly authStore = inject(AuthStore);

  readonly items = signal<PendingCostItem[]>([]);
  readonly nextCursor = signal<number | null>(null);
  readonly status = signal<'idle' | 'loading' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);

  // Estado de completado
  readonly completingLineId = signal<string | null>(null);
  readonly completeError = signal<string | null>(null);

  loadPendingCosts(reset = true): void {
    const wh = this.authStore.activeWarehouse();
    const cursor = reset ? undefined : this.nextCursor() ?? undefined;

    this.status.set('loading');
    this.errorMessage.set(null);

    this.inventoryService.getPendingCosts(wh?.id, cursor, 50).subscribe({
      next: (res) => {
        if (reset) {
          this.items.set(res.items);
        } else {
          this.items.set([...this.items(), ...res.items]);
        }
        this.nextCursor.set(res.next_cursor ?? null);
        this.status.set('success');
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando lista de costos pendientes.');
      }
    });
  }

  completeCost(lineId: string, unitCost: string, onSuccess?: () => void): void {
    this.completingLineId.set(lineId);
    this.completeError.set(null);

    const idempotencyKey = this.idempotencyService.generateKey();

    this.inventoryService.completeLineCost(lineId, unitCost.trim(), idempotencyKey).subscribe({
      next: () => {
        this.completingLineId.set(null);
        // Remover la línea costeada de la bandeja de pendientes
        this.items.set(this.items().filter((item) => item.line_id !== lineId));
        if (onSuccess) onSuccess();
      },
      error: (err) => {
        this.completingLineId.set(null);
        const code = err?.error?.error?.code;
        const msg = err?.error?.error?.message;
        if (code === 'cost_already_completed') {
          this.completeError.set('La línea ya contaba con costo asignado. Se actualizará la lista.');
          this.loadPendingCosts(true);
        } else {
          this.completeError.set(msg ?? 'Error al completar el costo de la línea.');
        }
      }
    });
  }
}
