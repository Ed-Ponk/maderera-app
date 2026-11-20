import { Injectable, computed, inject, signal } from '@angular/core';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { KardexEntry } from '../data-access/inventory.models';
import { AuthStore } from '../../../core/state/auth.store';

@Injectable()
export class KardexStore {
  private readonly inventoryService = inject(InventoryService);
  private readonly idempotencyService = inject(IdempotencyService);
  readonly authStore = inject(AuthStore);

  readonly selectedVariantId = signal<string | null>(null);
  readonly selectedVariantName = signal<string | null>(null);
  readonly selectedCanonicalKey = signal<string | null>(null);
  readonly entries = signal<KardexEntry[]>([]);
  readonly status = signal<'idle' | 'loading' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);

  // Estado de reversión
  readonly isReverting = signal<boolean>(false);
  readonly revertError = signal<string | null>(null);

  // Permisos reactivos
  readonly role = computed(() => this.authStore.role());
  readonly canViewCosts = computed(() => {
    const r = this.role();
    return r === 'dueño' || r === 'administrativo';
  });
  readonly canRevert = computed(() => {
    const r = this.role();
    return r === 'dueño' || r === 'administrativo' || r === 'encargado_almacen';
  });

  selectVariant(variantId: string, name?: string, canonicalKey?: string): void {
    this.selectedVariantId.set(variantId);
    this.selectedVariantName.set(name ?? null);
    this.selectedCanonicalKey.set(canonicalKey ?? null);
    this.loadKardex();
  }

  loadKardex(): void {
    const wh = this.authStore.activeWarehouse();
    const variantId = this.selectedVariantId();
    if (!wh || !variantId) {
      this.entries.set([]);
      this.status.set('idle');
      return;
    }

    this.status.set('loading');
    this.errorMessage.set(null);

    this.inventoryService.getKardex(wh.id, variantId).subscribe({
      next: (entries) => {
        this.entries.set(entries);
        this.status.set('success');
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando historial de kardex.');
      }
    });
  }

  revertDocument(documentId: string, reasonCode: string, observations: string, onSuccess?: () => void): void {
    if (!this.canRevert()) {
      this.revertError.set('No tienes permisos para revertir movimientos de inventario.');
      return;
    }

    this.isReverting.set(true);
    this.revertError.set(null);

    const idempotencyKey = this.idempotencyService.generateKey();
    this.inventoryService.registerReversal({ document_id: documentId, reason_code: reasonCode, observations }, idempotencyKey).subscribe({
      next: () => {
        this.isReverting.set(false);
        this.loadKardex(); // Refrescar historial
        if (onSuccess) onSuccess();
      },
      error: (err) => {
        this.isReverting.set(false);
        this.revertError.set(err?.error?.error?.message ?? 'Error al registrar la reversión del documento.');
      }
    });
  }
}
