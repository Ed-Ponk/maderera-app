import { Injectable, computed, inject, signal } from '@angular/core';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AdjustmentLineItem, MovementResponse, RegisterAdjustmentRequest } from '../data-access/inventory.models';
import { AuthStore } from '../../../core/state/auth.store';

@Injectable()
export class AdjustmentStore {
  private readonly inventoryService = inject(InventoryService);
  private readonly idempotencyService = inject(IdempotencyService);
  readonly authStore = inject(AuthStore);

  readonly reasonCode = signal<string>('conteo_fisico');
  readonly referenceText = signal<string>('');
  readonly observations = signal<string>('');
  readonly lines = signal<AdjustmentLineItem[]>([]);

  readonly currentIdempotencyKey = signal<string>(this.idempotencyService.generateKey());
  readonly status = signal<'idle' | 'saving' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);
  readonly lastResponse = signal<MovementResponse | null>(null);

  readonly isFormValid = computed(() => {
    if (this.lines().length === 0) return false;
    if (!this.observations().trim()) return false;
    return this.lines().every((l) => l.quantity_delta !== 0);
  });

  onFormValueChanged(): void {
    if (this.status() === 'error') {
      this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
      this.status.set('idle');
      this.errorMessage.set(null);
    }
  }

  setReasonCode(code: string): void {
    this.reasonCode.set(code);
    this.onFormValueChanged();
  }

  setReferenceText(ref: string): void {
    this.referenceText.set(ref);
    this.onFormValueChanged();
  }

  setObservations(obs: string): void {
    this.observations.set(obs);
    this.onFormValueChanged();
  }

  addLine(variantId: string, delta: number, currentStock?: number, variantName?: string, canonicalKey?: string): void {
    const existingIdx = this.lines().findIndex((l) => l.variant_id === variantId);

    if (existingIdx >= 0) {
      const updated = [...this.lines()];
      updated[existingIdx].quantity_delta = delta;
      if (currentStock !== undefined) {
        updated[existingIdx].current_stock = currentStock;
      }
      this.lines.set(updated);
    } else {
      this.lines.set([
        ...this.lines(),
        {
          variant_id: variantId,
          quantity_delta: delta,
          current_stock: currentStock ?? 0,
          variant_name: variantName,
          canonical_key: canonicalKey
        }
      ]);
    }
    this.onFormValueChanged();
  }

  updateLineDelta(index: number, delta: number): void {
    if (index >= 0 && index < this.lines().length) {
      const updated = [...this.lines()];
      updated[index].quantity_delta = delta;
      this.lines.set(updated);
      this.onFormValueChanged();
    }
  }

  removeLine(index: number): void {
    this.lines.set(this.lines().filter((_, i) => i !== index));
    this.onFormValueChanged();
  }

  submitAdjustment(): void {
    const wh = this.authStore.activeWarehouse();
    if (!wh) {
      this.errorMessage.set('Debe seleccionar una sede activa para registrar el ajuste.');
      return;
    }
    if (this.lines().length === 0) {
      this.errorMessage.set('Debe agregar al menos una línea de ajuste.');
      return;
    }
    if (!this.observations().trim()) {
      this.errorMessage.set('La observación es obligatoria para registrar un ajuste de inventario.');
      return;
    }

    const req: RegisterAdjustmentRequest = {
      warehouse_id: wh.id,
      reason_code: this.reasonCode(),
      reference_text: this.referenceText().trim() || undefined,
      observations: this.observations().trim(),
      lines: this.lines().map((l) => ({
        variant_id: l.variant_id,
        quantity_delta: l.quantity_delta
      }))
    };

    this.status.set('saving');
    this.errorMessage.set(null);

    this.inventoryService.registerAdjustment(req, this.currentIdempotencyKey()).subscribe({
      next: (res) => {
        this.status.set('success');
        this.lastResponse.set(res);
      },
      error: (err) => {
        this.status.set('error');
        const code = err?.error?.error?.code;
        const msg = err?.error?.error?.message;
        if (code === 'idempotency_key_reused' || code === 'idempotency_hash_mismatch') {
          this.errorMessage.set('Conflicto con la clave de envío. Se ha generado una clave nueva; reintente.');
          this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
        } else {
          this.errorMessage.set(msg ?? 'Error al registrar el ajuste de inventario.');
        }
      }
    });
  }

  resetForm(): void {
    this.lines.set([]);
    this.referenceText.set('');
    this.observations.set('');
    this.status.set('idle');
    this.errorMessage.set(null);
    this.lastResponse.set(null);
    this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
  }
}
