import { Injectable, computed, inject, signal } from '@angular/core';
import { InventoryService } from '../data-access/inventory.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { IngressLineItem, MovementResponse, RegisterIngressRequest } from '../data-access/inventory.models';
import { AuthStore } from '../../../core/state/auth.store';

@Injectable()
export class EntryStore {
  private readonly inventoryService = inject(InventoryService);
  private readonly idempotencyService = inject(IdempotencyService);
  readonly authStore = inject(AuthStore);

  readonly reasonCode = signal<string>('compra_aserradero');
  readonly supplier = signal<string>('');
  readonly referenceText = signal<string>('');
  readonly observations = signal<string>('');
  readonly lines = signal<IngressLineItem[]>([]);

  // Ciclo de vida de idempotencia
  readonly currentIdempotencyKey = signal<string>(this.idempotencyService.generateKey());
  readonly status = signal<'idle' | 'saving' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);
  readonly lastResponse = signal<MovementResponse | null>(null);

  // Computados
  readonly totalLinesCount = computed(() => this.lines().length);
  readonly totalUnitsCount = computed(() => this.lines().reduce((acc, l) => acc + (l.quantity || 0), 0));
  readonly isEncargado = computed(() => this.authStore.role() === 'encargado_almacen');
  readonly canInputCost = computed(() => {
    const role = this.authStore.role();
    return role === 'dueño' || role === 'administrativo';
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

  setSupplier(sup: string): void {
    this.supplier.set(sup);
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

  addLine(variantId: string, quantity: number, variantName?: string, canonicalKey?: string, unitCost?: string): void {
    const costToSet = this.isEncargado() ? undefined : (unitCost ? unitCost.trim() : undefined);
    const existingIdx = this.lines().findIndex((l) => l.variant_id === variantId);

    if (existingIdx >= 0) {
      const updated = [...this.lines()];
      updated[existingIdx].quantity += quantity;
      if (costToSet !== undefined) {
        updated[existingIdx].unit_cost = costToSet;
      }
      this.lines.set(updated);
    } else {
      this.lines.set([
        ...this.lines(),
        {
          variant_id: variantId,
          quantity,
          unit_cost: costToSet,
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

  updateLineCost(index: number, cost: string): void {
    if (this.isEncargado()) return; // Encargado no puede registrar costo bajo ninguna circunstancia
    if (index >= 0 && index < this.lines().length) {
      const updated = [...this.lines()];
      updated[index].unit_cost = cost ? cost.trim() : undefined;
      this.lines.set(updated);
      this.onFormValueChanged();
    }
  }

  removeLine(index: number): void {
    this.lines.set(this.lines().filter((_, i) => i !== index));
    this.onFormValueChanged();
  }

  submitIngress(): void {
    const wh = this.authStore.activeWarehouse();
    if (!wh) {
      this.errorMessage.set('Debe seleccionar una sede activa para registrar el ingreso.');
      return;
    }
    if (this.lines().length === 0) {
      this.errorMessage.set('Debe agregar al menos una línea de mercadería.');
      return;
    }

    // Si es encargado, omitir estrictamente cualquier campo de costo en el payload
    const payloadLines = this.lines().map((l) => ({
      variant_id: l.variant_id,
      quantity: l.quantity,
      unit_cost: this.isEncargado() ? undefined : l.unit_cost
    }));

    const req: RegisterIngressRequest = {
      warehouse_id: wh.id,
      reason_code: this.reasonCode(),
      supplier: this.supplier().trim() || undefined,
      reference_text: this.referenceText().trim() || undefined,
      observations: this.observations().trim() || undefined,
      lines: payloadLines
    };

    this.status.set('saving');
    this.errorMessage.set(null);

    this.inventoryService.registerIngress(req, this.currentIdempotencyKey()).subscribe({
      next: (res) => {
        this.status.set('success');
        this.lastResponse.set(res);
      },
      error: (err) => {
        this.status.set('error');
        const code = err?.error?.error?.code;
        const msg = err?.error?.error?.message;
        if (code === 'unit_cost_not_allowed') {
          this.errorMessage.set('El rol encargado de almacén no puede registrar costos. Omita el costo.');
        } else if (code === 'idempotency_key_reused' || code === 'idempotency_hash_mismatch') {
          this.errorMessage.set('Conflicto con la clave de envío. Se ha generado una clave nueva; reintente.');
          this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
        } else {
          this.errorMessage.set(msg ?? 'Error al registrar el ingreso.');
        }
      }
    });
  }

  resetForm(): void {
    this.lines.set([]);
    this.supplier.set('');
    this.referenceText.set('');
    this.observations.set('');
    this.status.set('idle');
    this.errorMessage.set(null);
    this.lastResponse.set(null);
    // Generar clave de idempotencia fresca para la nueva transacción
    this.currentIdempotencyKey.set(this.idempotencyService.generateKey());
  }
}
