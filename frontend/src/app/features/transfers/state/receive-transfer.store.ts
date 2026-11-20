import { Injectable, computed, inject, signal } from '@angular/core';
import { TransfersService } from '../data-access/transfers.service';
import { DifferenceReason, Transfer, TransferLine } from '../data-access/transfers.models';
import { IdempotencyService } from '../../../core/services/idempotency.service';
import { Router } from '@angular/router';

export interface ReceiveLineItemState {
  transfer_line_id: string;
  variant_id: string;
  variant_name: string;
  canonical_key: string;
  quantity_dispatched: number;
  quantity_received: number;
  difference_reason: DifferenceReason | null;
  difference_observation: string;
  unit_cost?: string | null;
}

@Injectable({
  providedIn: 'root'
})
export class ReceiveTransferStore {
  private readonly transfersService = inject(TransfersService);
  private readonly idempotencyService = inject(IdempotencyService);
  private readonly router = inject(Router);

  readonly transfer = signal<Transfer | null>(null);
  readonly lines = signal<ReceiveLineItemState[]>([]);
  readonly isLoading = signal<boolean>(false);
  readonly isSubmitting = signal<boolean>(false);
  readonly errorMessage = signal<string | null>(null);
  readonly isSuccess = signal<boolean>(false);

  readonly hasDifferences = computed(() => {
    return this.lines().some((l) => l.quantity_received < l.quantity_dispatched);
  });

  // Precision 1: Cuando quantity_received < quantity_dispatched, exige TANTO difference_reason
  // (faltante | danado) COMO difference_observation antes de habilitar el botón de confirmar.
  readonly canConfirm = computed(() => {
    const list = this.lines();
    if (list.length === 0 || this.isSubmitting() || this.isLoading()) {
      return false;
    }

    for (const l of list) {
      if (l.quantity_received < 0 || l.quantity_received > l.quantity_dispatched) {
        return false;
      }
      if (l.quantity_received < l.quantity_dispatched) {
        if (!l.difference_reason || (l.difference_reason !== 'faltante' && l.difference_reason !== 'danado')) {
          return false;
        }
        if (!l.difference_observation || l.difference_observation.trim().length === 0) {
          return false;
        }
      }
    }

    return true;
  });

  loadTransfer(id: string): void {
    this.isLoading.set(true);
    this.errorMessage.set(null);
    this.isSuccess.set(false);

    this.transfersService.getTransfer(id).subscribe({
      next: (t) => {
        this.transfer.set(t);
        const lineStates: ReceiveLineItemState[] = (t.lines || []).map((l: TransferLine) => ({
          transfer_line_id: l.id,
          variant_id: l.variant_id,
          variant_name: l.variant_name || l.canonical_key || 'Madera',
          canonical_key: l.canonical_key || l.variant_id.substring(0, 8),
          quantity_dispatched: l.quantity_dispatched,
          quantity_received: l.quantity_received ?? l.quantity_dispatched,
          difference_reason: l.difference_reason ?? null,
          difference_observation: l.difference_observation ?? '',
          unit_cost: l.unit_cost
        }));
        this.lines.set(lineStates);
        this.isLoading.set(false);
      },
      error: (err) => {
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando transferencia');
        this.isLoading.set(false);
      }
    });
  }

  updateQuantityReceived(transferLineId: string, qty: number): void {
    this.lines.update((current) =>
      current.map((line) => {
        if (line.transfer_line_id !== transferLineId) return line;

        const sanitized = Math.max(0, Math.min(qty, line.quantity_dispatched));
        const hasDiff = sanitized < line.quantity_dispatched;

        return {
          ...line,
          quantity_received: sanitized,
          difference_reason: hasDiff ? line.difference_reason : null,
          difference_observation: hasDiff ? line.difference_observation : ''
        };
      })
    );
  }

  updateDifferenceReason(transferLineId: string, reason: DifferenceReason | null): void {
    this.lines.update((current) =>
      current.map((line) => {
        if (line.transfer_line_id !== transferLineId) return line;
        return {
          ...line,
          difference_reason: reason
        };
      })
    );
  }

  updateDifferenceObservation(transferLineId: string, obs: string): void {
    this.lines.update((current) =>
      current.map((line) => {
        if (line.transfer_line_id !== transferLineId) return line;
        return {
          ...line,
          difference_observation: obs
        };
      })
    );
  }

  confirmReceipt(): void {
    const t = this.transfer();
    if (!t || !this.canConfirm()) return;

    this.isSubmitting.set(true);
    this.errorMessage.set(null);

    const payloadLines = this.lines().map((l) => ({
      transfer_line_id: l.transfer_line_id,
      variant_id: l.variant_id,
      quantity_received: l.quantity_received,
      difference_reason: l.quantity_received < l.quantity_dispatched ? l.difference_reason : undefined,
      difference_observation: l.quantity_received < l.quantity_dispatched ? l.difference_observation.trim() : undefined
    }));

    const idempotencyKey = this.idempotencyService.getOrCreateKey(
      `receive_transfer_${t.id}`,
      { transfer_id: t.id, lines: payloadLines }
    );

    this.transfersService.receiveTransfer(t.id, { lines: payloadLines }, idempotencyKey).subscribe({
      next: () => {
        this.idempotencyService.renewKey(`receive_transfer_${t.id}`);
        this.isSubmitting.set(false);
        this.isSuccess.set(true);
        setTimeout(() => {
          this.router.navigate(['/transferencias/pendientes']);
        }, 1500);
      },
      error: (err) => {
        this.isSubmitting.set(false);
        this.errorMessage.set(err?.error?.error?.message ?? 'Error al confirmar la recepción');
      }
    });
  }
}
