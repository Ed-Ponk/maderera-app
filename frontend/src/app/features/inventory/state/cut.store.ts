import { Injectable, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { InventoryService } from '../data-access/inventory.service';
import { AuthStore } from '../../../core/state/auth.store';
import { IdempotencyService } from '../../../core/services/idempotency.service';
import { SelectedVariantPayload } from '../ui/components/variant-picker-modal.component';

export interface CutPieceItem {
  variant: SelectedVariantPayload;
  quantity: number;
}

export function parseNumberAttr(val: any): number {
  if (val === undefined || val === null) return 0;
  const num = Number(val);
  return isNaN(num) ? 0 : num;
}

export function calculateTablonPT(attrs?: Record<string, any>): number {
  if (!attrs) return 0;
  const t = parseNumberAttr(attrs['espesor']);
  const w = parseNumberAttr(attrs['ancho']);
  const l = parseNumberAttr(attrs['largo']);
  if (t <= 0 || w <= 0 || l <= 0) return 0;
  return (t * w * l) / 12.0;
}

export function calculateTriplayAreaM2(attrs?: Record<string, any>): number {
  if (!attrs) return 0;
  const w = parseNumberAttr(attrs['ancho']);
  const l = parseNumberAttr(attrs['largo']);
  if (w <= 0 || l <= 0) return 0;
  return w * l;
}

@Injectable({
  providedIn: 'root'
})
export class CutStore {
  private readonly inventoryService = inject(InventoryService);
  private readonly authStore = inject(AuthStore);
  private readonly idempotencyService = inject(IdempotencyService);
  private readonly router = inject(Router);

  readonly originalVariant = signal<SelectedVariantPayload | null>(null);
  readonly originalStock = signal<number>(0);
  readonly pieces = signal<CutPieceItem[]>([]);
  readonly wasteReasonCode = signal<string>('merma_corte');
  readonly wasteObservation = signal<string>('');
  readonly observations = signal<string>('');

  readonly isLoadingStock = signal<boolean>(false);
  readonly isSubmitting = signal<boolean>(false);
  readonly errorMessage = signal<string | null>(null);
  readonly isSuccess = signal<boolean>(false);

  readonly isTablon = computed(() => {
    const v = this.originalVariant();
    return v?.product_type_id === 'tablon' || v?.canonical_key?.startsWith('tablon:');
  });

  readonly isTriplay = computed(() => {
    const v = this.originalVariant();
    return v?.product_type_id === 'triplay' || v?.canonical_key?.startsWith('triplay:');
  });

  readonly unitLabel = computed(() => {
    return this.isTablon() ? 'PT' : 'm²';
  });

  readonly originalMeasure = computed(() => {
    const v = this.originalVariant();
    if (!v) return 0;
    if (this.isTablon()) {
      return calculateTablonPT(v.attributes);
    }
    return calculateTriplayAreaM2(v.attributes);
  });

  readonly piecesMeasure = computed(() => {
    const list = this.pieces();
    const isTab = this.isTablon();
    let sum = 0;
    for (const p of list) {
      const m = isTab
        ? calculateTablonPT(p.variant.attributes)
        : calculateTriplayAreaM2(p.variant.attributes);
      sum += m * p.quantity;
    }
    return sum;
  });

  // Balance: pieces - original. Epsilon = 0.0001
  readonly balance = computed(() => {
    return this.piecesMeasure() - this.originalMeasure();
  });

  readonly isExceeded = computed(() => {
    if (!this.originalVariant() || this.pieces().length === 0) return false;
    return this.balance() > 0.0001;
  });

  readonly isExact = computed(() => {
    if (!this.originalVariant() || this.pieces().length === 0) return false;
    return Math.abs(this.balance()) <= 0.0001;
  });

  readonly hasWaste = computed(() => {
    if (!this.originalVariant() || this.pieces().length === 0) return false;
    return this.balance() < -0.0001;
  });

  readonly wasteAmount = computed(() => {
    if (!this.hasWaste()) return '0.0000';
    return Math.abs(this.balance()).toFixed(4);
  });

  readonly canSubmit = computed(() => {
    const orig = this.originalVariant();
    const list = this.pieces();
    const stock = this.originalStock();

    if (!orig || stock < 1 || list.length === 0) return false;
    if (this.isExceeded() || this.isSubmitting() || this.isLoadingStock()) return false;

    for (const p of list) {
      if (!p.variant || p.quantity <= 0) return false;
    }

    if (this.hasWaste()) {
      if (!this.wasteReasonCode().trim()) return false;
      if (!this.wasteObservation().trim()) return false;
    }

    return true;
  });

  selectOriginalVariant(v: SelectedVariantPayload): void {
    this.originalVariant.set(v);
    this.pieces.set([]);
    this.wasteObservation.set('');
    this.errorMessage.set(null);

    const activeWh = this.authStore.activeWarehouse();
    if (!activeWh) {
      this.originalStock.set(0);
      return;
    }

    this.isLoadingStock.set(true);
    this.inventoryService.getStock(activeWh.id).subscribe({
      next: (balances) => {
        const found = balances.find((b) => b.variant_id === v.id);
        this.originalStock.set(found?.current_stock ?? 0);
        this.isLoadingStock.set(false);
      },
      error: () => {
        this.originalStock.set(0);
        this.isLoadingStock.set(false);
      }
    });
  }

  addPiece(v: SelectedVariantPayload, quantity = 1): void {
    this.pieces.update((current) => {
      const existing = current.find((p) => p.variant.id === v.id);
      if (existing) {
        return current.map((p) =>
          p.variant.id === v.id ? { ...p, quantity: p.quantity + quantity } : p
        );
      }
      return [
        ...current,
        {
          variant: v,
          quantity: Math.max(1, quantity)
        }
      ];
    });
  }

  updatePieceQuantity(index: number, quantity: number): void {
    this.pieces.update((current) => {
      const copy = [...current];
      if (copy[index]) {
        copy[index] = { ...copy[index], quantity: Math.max(1, quantity) };
      }
      return copy;
    });
  }

  removePiece(index: number): void {
    this.pieces.update((current) => current.filter((_, i) => i !== index));
  }

  setWasteReasonCode(code: string): void {
    this.wasteReasonCode.set(code);
  }

  setWasteObservation(obs: string): void {
    this.wasteObservation.set(obs);
  }

  setObservations(obs: string): void {
    this.observations.set(obs);
  }

  submitCut(): void {
    if (!this.canSubmit()) return;

    const orig = this.originalVariant();
    const activeWh = this.authStore.activeWarehouse();
    if (!orig || !activeWh) return;

    this.isSubmitting.set(true);
    this.errorMessage.set(null);

    const payload = {
      warehouse_id: activeWh.id,
      original_variant_id: orig.id,
      pieces: this.pieces().map((p) => ({
        variant_id: p.variant.id,
        quantity: p.quantity
      })),
      waste_reason_code: this.hasWaste() ? this.wasteReasonCode() : undefined,
      waste_observation: this.hasWaste() ? this.wasteObservation().trim() : undefined,
      observations: this.observations().trim() || undefined
    };

    const idempotencyKey = this.idempotencyService.getOrCreateKey('register_cut', payload);

    this.inventoryService.registerCut(payload, idempotencyKey).subscribe({
      next: () => {
        this.idempotencyService.renewKey('register_cut');
        this.isSubmitting.set(false);
        this.isSuccess.set(true);
        setTimeout(() => {
          this.router.navigate(['/inventario/stock']);
        }, 1500);
      },
      error: (err) => {
        this.isSubmitting.set(false);
        this.errorMessage.set(
          err?.error?.error?.message ?? 'Error al registrar el corte atómico'
        );
      }
    });
  }
}
