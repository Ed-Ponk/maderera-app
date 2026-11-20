import { Injectable, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { TransfersService } from '../data-access/transfers.service';
import { AuthStore } from '../../../core/state/auth.store';
import { IdempotencyService } from '../../../core/services/idempotency.service';
import { Warehouse } from '../../../core/models/warehouse.models';

export interface DispatchLineItem {
  variant_id: string;
  variant_name: string;
  canonical_key: string;
  quantity: number;
}

@Injectable({
  providedIn: 'root'
})
export class TransferCreateStore {
  private readonly transfersService = inject(TransfersService);
  private readonly authStore = inject(AuthStore);
  private readonly idempotencyService = inject(IdempotencyService);
  private readonly router = inject(Router);

  readonly destinationWarehouseId = signal<string>('');
  readonly lines = signal<DispatchLineItem[]>([]);
  readonly isSubmitting = signal<boolean>(false);
  readonly errorMessage = signal<string | null>(null);
  readonly isSuccess = signal<boolean>(false);

  readonly originWarehouse = computed<Warehouse | null>(() => {
    return this.authStore.activeWarehouse();
  });

  readonly availableDestinationWarehouses = computed(() => {
    const origin = this.originWarehouse();
    const all = this.authStore.availableWarehouses();
    if (!origin) return all;
    return all.filter((w) => w.id !== origin.id);
  });

  readonly canSubmit = computed(() => {
    const destId = this.destinationWarehouseId();
    const origin = this.originWarehouse();
    const items = this.lines();

    if (!origin || !destId || origin.id === destId) return false;
    if (items.length === 0) return false;
    if (this.isSubmitting()) return false;

    for (const item of items) {
      if (!item.variant_id || item.quantity <= 0) {
        return false;
      }
    }

    return true;
  });

  setDestinationWarehouse(id: string): void {
    this.destinationWarehouseId.set(id);
  }

  addLine(variantId: string, name: string, key: string, quantity = 1): void {
    this.lines.update((current) => {
      const existing = current.find((l) => l.variant_id === variantId);
      if (existing) {
        return current.map((l) =>
          l.variant_id === variantId ? { ...l, quantity: l.quantity + quantity } : l
        );
      }
      return [
        ...current,
        {
          variant_id: variantId,
          variant_name: name,
          canonical_key: key,
          quantity: Math.max(1, quantity)
        }
      ];
    });
  }

  updateLineQuantity(index: number, quantity: number): void {
    this.lines.update((current) => {
      const copy = [...current];
      if (copy[index]) {
        copy[index] = { ...copy[index], quantity: Math.max(1, quantity) };
      }
      return copy;
    });
  }

  removeLine(index: number): void {
    this.lines.update((current) => current.filter((_, i) => i !== index));
  }

  submitDispatch(): void {
    if (!this.canSubmit()) return;

    const origin = this.originWarehouse();
    if (!origin) return;

    this.isSubmitting.set(true);
    this.errorMessage.set(null);

    const payload = {
      origin_warehouse_id: origin.id,
      destination_warehouse_id: this.destinationWarehouseId(),
      lines: this.lines().map((l) => ({
        variant_id: l.variant_id,
        quantity: l.quantity
      }))
    };

    const idempotencyKey = this.idempotencyService.getOrCreateKey(
      'dispatch_transfer',
      payload
    );

    this.transfersService.dispatchTransfer(payload, idempotencyKey).subscribe({
      next: () => {
        this.idempotencyService.renewKey('dispatch_transfer');
        this.isSubmitting.set(false);
        this.isSuccess.set(true);
        setTimeout(() => {
          this.router.navigate(['/transferencias/pendientes']);
        }, 1500);
      },
      error: (err) => {
        this.isSubmitting.set(false);
        this.errorMessage.set(err?.error?.error?.message ?? 'Error al despachar la transferencia');
      }
    });
  }
}
