import { Injectable, computed, inject, signal } from '@angular/core';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { ExitLineItem, MovementResponse, RegisterExitRequest } from '../data-access/inventory.models';
import { AuthStore } from '../../../core/state/auth.store';

@Injectable()
export class ExitStore {
  private readonly inventoryService = inject(InventoryService);
  private readonly idempotencyService = inject(IdempotencyService);
  readonly authStore = inject(AuthStore);

  readonly reasonCode = signal<string>('venta_mostrador');
  readonly referenceText = signal<string>('');
  readonly observations = signal<string>('');
  readonly lines = signal<ExitLineItem[]>([]);

  readonly currentIdempotencyKey = signal<string>(this.idempotencyService.generateKey());
  readonly status = signal<'idle' | 'saving' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);
  readonly lastResponse = signal<MovementResponse | null>(null);

  // Computados de rol y permisos
  readonly role = computed(() => this.authStore.role());
  readonly isEncargado = computed(() => this.role() === 'encargado_almacen');
  readonly canNegativeStockExit = computed(() => {
    const r = this.role();
    return r === 'dueño' || r === 'administrativo' || r === 'ventas';
  });

  // Evaluación de saldo proyectado
  readonly hasNegativeProjectedStock = computed(() => {
    return this.lines().some((l) => {
      const stock = l.current_stock ?? 0;
      return stock - l.quantity < 0;
    });
  });

  // Si algún saldo queda < 0 y el rol es encargado: bloqueo terminal
  readonly isBlockedByNegativeStockRole = computed(() => {
    return this.isEncargado() && this.hasNegativeProjectedStock();
  });

  // Si algún saldo queda < 0 y el rol puede (dueño/admin/ventas): observación obligatoria
  readonly requiresObservation = computed(() => {
    return this.hasNegativeProjectedStock() && this.canNegativeStockExit();
  });

  readonly isFormValid = computed(() => {
    if (this.lines().length === 0) return false;
    if (this.isBlockedByNegativeStockRole()) return false;
    if (this.requiresObservation() && !this.observations().trim()) return false;
    return true;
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

  addLine(variantId: string, quantity: number, currentStock?: number, variantName?: string, canonicalKey?: string): void {
    const existingIdx = this.lines().findIndex((l) => l.variant_id === variantId);

    if (existingIdx >= 0) {
      const updated = [...this.lines()];
      updated[existingIdx].quantity += quantity;
      if (currentStock !== undefined) {
        updated[existingIdx].current_stock = currentStock;
      }
      this.lines.set(updated);
    } else {
      this.lines.set([
        ...this.lines(),
        {
          variant_id: variantId,
          quantity,
          current_stock: currentStock ?? 0,
          variant_name: variantName,
          canonical_key: canonicalKey
        }
      ]);
    }
    this.onFormValueChanged();
  }

  updateLineQuantity(index: number, quantity: number): void {
    if (index >= 0 && index < this.lines().length) {
      const updated = [...this.lines()];
      updated[index].quantity = Math.max(1, quantity);
      this.lines.set(updated);
      this.onFormValueChanged();
    }
  }

  removeLine(index: number): void {
    this.lines.set(this.lines().filter((_, i) => i !== index));
    this.onFormValueChanged();
  }

  submitExit(): void {
    const wh = this.authStore.activeWarehouse();
    if (!wh) {
      this.errorMessage.set('Debe seleccionar una sede activa para registrar la salida.');
      return;
    }
    if (this.lines().length === 0) {
      this.errorMessage.set('Debe agregar al menos una línea de salida.');
      return;
    }
    if (this.isBlockedByNegativeStockRole()) {
      this.errorMessage.set(
        'Tu rol (Encargado de almacén) no tiene permiso para registrar salidas que dejen el stock en negativo. Solicita a Ventas o a un Administrador registrar esta salida.'
      );
      return;
    }
    if (this.requiresObservation() && !this.observations().trim()) {
      this.errorMessage.set('La observación es obligatoria cuando la salida deja partidas con stock en negativo.');
      return;
    }

    const req: RegisterExitRequest = {
      warehouse_id: wh.id,
      reason_code: this.reasonCode(),
      reference_text: this.referenceText().trim() || undefined,
      observations: this.observations().trim() || undefined,
      lines: this.lines().map((l) => ({
        variant_id: l.variant_id,
        quantity: l.quantity
      }))
    };

    this.status.set('saving');
    this.errorMessage.set(null);

    this.inventoryService.registerExit(req, this.currentIdempotencyKey()).subscribe({
      next: (res) => {
        this.status.set('success');
        this.lastResponse.set(res);
      },
      error: (err) => {
        this.status.set('error');
        const code = err?.error?.error?.code;
        const msg = err?.error?.error?.message;
        if (code === 'insufficient_stock') {
          this.errorMessage.set('Stock insuficiente en la sede para completar la salida.');
        } else if (code === 'negative_stock_forbidden') {
          this.errorMessage.set('Tu rol no tiene permiso para registrar salidas que dejen saldo en negativo.');
        } else if (code === 'idempotency_key_reused' || code === 'idempotency_hash_mismatch') {
          this.errorMessage.set('Conflicto con la clave de envío. Se ha generado una clave nueva; reintente.');
          this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
        } else {
          this.errorMessage.set(msg ?? 'Error al registrar la salida.');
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
