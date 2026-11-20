import { Injectable, computed, inject, signal } from '@angular/core';
import { TransfersService } from '../data-access/transfers.service';
import { Transfer, TransferStatus } from '../data-access/transfers.models';
import { AuthStore } from '../../../core/state/auth.store';
import { IdempotencyService } from '../../../core/services/idempotency.service';

@Injectable({
  providedIn: 'root'
})
export class PendingTransfersStore {
  private readonly transfersService = inject(TransfersService);
  private readonly authStore = inject(AuthStore);
  private readonly idempotencyService = inject(IdempotencyService);

  readonly transfers = signal<Transfer[]>([]);
  readonly isLoading = signal<boolean>(false);
  readonly errorMessage = signal<string | null>(null);
  readonly successMessage = signal<string | null>(null);
  readonly selectedStatusTab = signal<TransferStatus>('despachada');

  // Cancel modal state
  readonly cancelingTransfer = signal<Transfer | null>(null);
  readonly cancelObservation = signal<string>('');
  readonly isCanceling = signal<boolean>(false);
  readonly cancelError = signal<string | null>(null);

  readonly pendingReceipts = computed(() => {
    const activeWh = this.authStore.activeWarehouse();
    const all = this.transfers();
    if (!activeWh) return all.filter((t) => t.status === 'despachada');
    // For pending receipts, show transfers where destination is active warehouse
    return all.filter((t) => t.status === 'despachada' && t.destination_warehouse_id === activeWh.id);
  });

  readonly filteredTransfers = computed(() => {
    const tab = this.selectedStatusTab();
    const activeWh = this.authStore.activeWarehouse();
    const all = this.transfers();

    return all.filter((t) => {
      if (t.status !== tab) return false;
      if (!activeWh) return true;
      // Show if active warehouse is origin or destination
      return t.origin_warehouse_id === activeWh.id || t.destination_warehouse_id === activeWh.id;
    });
  });

  loadTransfers(): void {
    const activeWh = this.authStore.activeWarehouse();
    this.isLoading.set(true);
    this.errorMessage.set(null);

    this.transfersService.getTransfers({
      warehouse_id: activeWh?.id
    }).subscribe({
      next: (list) => {
        this.transfers.set(list);
        this.isLoading.set(false);
      },
      error: (err) => {
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando transferencias');
        this.isLoading.set(false);
      }
    });
  }

  setStatusTab(tab: TransferStatus): void {
    this.selectedStatusTab.set(tab);
  }

  openCancelModal(transfer: Transfer): void {
    this.cancelingTransfer.set(transfer);
    this.cancelObservation.set('');
    this.cancelError.set(null);
  }

  closeCancelModal(): void {
    this.cancelingTransfer.set(null);
    this.cancelObservation.set('');
    this.cancelError.set(null);
  }

  setCancelObservation(obs: string): void {
    this.cancelObservation.set(obs);
    if (this.cancelError()) {
      this.cancelError.set(null);
    }
  }

  confirmCancel(): void {
    const transfer = this.cancelingTransfer();
    if (!transfer) return;

    const obs = this.cancelObservation().trim();
    if (!obs) {
      this.cancelError.set('La observación es obligatoria para anular una transferencia.');
      return;
    }

    this.isCanceling.set(true);
    this.cancelError.set(null);

    const idempotencyKey = this.idempotencyService.getOrCreateKey(
      `cancel_transfer_${transfer.id}`,
      { id: transfer.id, observation: obs }
    );

    this.transfersService.cancelTransfer(transfer.id, { observations: obs }, idempotencyKey).subscribe({
      next: () => {
        this.idempotencyService.renewKey(`cancel_transfer_${transfer.id}`);
        this.isCanceling.set(false);
        this.closeCancelModal();
        this.successMessage.set('Transferencia anulada exitosamente. El saldo en origen ha sido restaurado.');
        this.loadTransfers();
      },
      error: (err) => {
        this.isCanceling.set(false);
        this.cancelError.set(err?.error?.error?.message ?? 'Error al anular la transferencia.');
      }
    });
  }

  canCancel(transfer: Transfer): boolean {
    if (transfer.status !== 'despachada') return false;
    const role = this.authStore.role();
    if (role === 'ventas') return false;
    if (role === 'dueño' || role === 'administrativo') return true;

    // Encargado only if active warehouse is origin
    const activeWh = this.authStore.activeWarehouse();
    return role === 'encargado_almacen' && transfer.origin_warehouse_id === activeWh?.id;
  }

  canReceive(transfer: Transfer): boolean {
    if (transfer.status !== 'despachada') return false;
    const activeWh = this.authStore.activeWarehouse();
    return transfer.destination_warehouse_id === activeWh?.id;
  }
}
