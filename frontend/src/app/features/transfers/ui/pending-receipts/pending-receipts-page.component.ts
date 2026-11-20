import { Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { PendingTransfersStore } from '../../state/pending-transfers.store';
import { AuthStore } from '../../../../core/state/auth.store';
import { TransferStatus } from '../../data-access/transfers.models';

@Component({
  selector: 'app-pending-receipts-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  template: `
    <div class="max-w-2xl mx-auto p-4 space-y-4 pb-20">
      <!-- Encabezado con acción rápida -->
      <div class="flex items-center justify-between border-b pb-3 border-gray-200">
        <div>
          <h1 class="text-xl font-bold text-gray-900 leading-tight">Transferencias</h1>
          <p class="text-xs text-gray-500">
            Sede activa: <strong class="text-gray-800">{{ authStore.activeWarehouse()?.name || 'Todas' }}</strong>
          </p>
        </div>

        @if (canCreateTransfer()) {
          <a
            routerLink="/transferencias/nueva"
            class="px-3 py-2 bg-amber-800 hover:bg-amber-900 text-white font-semibold text-xs rounded-xl shadow-sm transition-all"
          >
            + Nueva
          </a>
        }
      </div>

      <!-- Alertas -->
      @if (store.successMessage()) {
        <div class="p-3 bg-emerald-50 border border-emerald-200 text-emerald-800 rounded-xl text-xs font-semibold">
          {{ store.successMessage() }}
        </div>
      }
      @if (store.errorMessage()) {
        <div class="p-3 bg-red-50 border border-red-200 text-red-700 rounded-xl text-xs font-medium">
          {{ store.errorMessage() }}
        </div>
      }

      <!-- Pestañas de Estado -->
      <div class="flex border-b border-gray-200 text-xs font-semibold">
        <button
          type="button"
          (click)="selectTab('despachada')"
          [class.border-amber-700]="store.selectedStatusTab() === 'despachada'"
          [class.text-amber-800]="store.selectedStatusTab() === 'despachada'"
          [class.border-transparent]="store.selectedStatusTab() !== 'despachada'"
          [class.text-gray-500]="store.selectedStatusTab() !== 'despachada'"
          class="pb-2 px-3 border-b-2 font-bold transition-colors"
        >
          Por Recibir (Pendientes)
        </button>
        <button
          type="button"
          (click)="selectTab('recibida')"
          [class.border-amber-700]="store.selectedStatusTab() === 'recibida'"
          [class.text-amber-800]="store.selectedStatusTab() === 'recibida'"
          [class.border-transparent]="store.selectedStatusTab() !== 'recibida'"
          [class.text-gray-500]="store.selectedStatusTab() !== 'recibida'"
          class="pb-2 px-3 border-b-2 font-bold transition-colors"
        >
          Recibidas
        </button>
        <button
          type="button"
          (click)="selectTab('anulada')"
          [class.border-amber-700]="store.selectedStatusTab() === 'anulada'"
          [class.text-amber-800]="store.selectedStatusTab() === 'anulada'"
          [class.border-transparent]="store.selectedStatusTab() !== 'anulada'"
          [class.text-gray-500]="store.selectedStatusTab() !== 'anulada'"
          class="pb-2 px-3 border-b-2 font-bold transition-colors"
        >
          Anuladas
        </button>
      </div>

      <!-- Lista de Transferencias -->
      @if (store.isLoading()) {
        <div class="py-12 text-center text-sm text-gray-400">Cargando transferencias...</div>
      } @else if (store.filteredTransfers().length === 0) {
        <div class="py-12 text-center text-sm text-gray-400">
          No hay transferencias en estado "{{ store.selectedStatusTab() }}" para esta sede.
        </div>
      } @else {
        <div class="space-y-3">
          @for (t of store.filteredTransfers(); track t.id) {
            <div class="bg-white rounded-xl border border-gray-200 p-4 shadow-sm space-y-3">
              <div class="flex items-center justify-between">
                <div>
                  <span class="text-xs font-mono font-bold text-gray-700">TR-{{ t.id.substring(0, 8) }}</span>
                  <div class="text-[11px] text-gray-400 font-mono">{{ t.dispatched_at | date:'dd/MM/yyyy HH:mm' }}</div>
                </div>
                <span
                  class="inline-flex items-center px-2 py-0.5 rounded text-xs font-bold"
                  [ngClass]="{
                    'bg-amber-100 text-amber-800': t.status === 'despachada',
                    'bg-emerald-100 text-emerald-800': t.status === 'recibida',
                    'bg-rose-100 text-rose-800': t.status === 'anulada'
                  }"
                >
                  {{ t.status | uppercase }}
                </span>
              </div>

              <!-- Sedes Origen -> Destino -->
              <div class="bg-gray-50 rounded-lg p-2 text-xs flex items-center justify-between">
                <div>
                  <span class="text-gray-400 block text-[10px]">ORIGEN</span>
                  <span class="font-bold text-gray-800">{{ t.origin_warehouse_name || ('Sede ' + t.origin_warehouse_id.substring(0, 8)) }}</span>
                </div>
                <span class="text-gray-400 font-bold">➔</span>
                <div class="text-right">
                  <span class="text-gray-400 block text-[10px]">DESTINO</span>
                  <span class="font-bold text-gray-800">{{ t.destination_warehouse_name || ('Sede ' + t.destination_warehouse_id.substring(0, 8)) }}</span>
                </div>
              </div>

              <!-- Resumen de Líneas -->
              <div class="text-xs text-gray-600">
                <span class="font-medium">{{ t.lines.length }} madera(s) en tránsito</span>
              </div>

              <!-- Acciones -->
              <div class="flex items-center justify-end gap-2 pt-2 border-t border-gray-100">
                @if (store.canCancel(t)) {
                  <button
                    type="button"
                    (click)="store.openCancelModal(t)"
                    class="px-3 py-1.5 text-xs text-rose-700 bg-rose-50 hover:bg-rose-100 font-semibold rounded-lg transition-colors"
                  >
                    Anular
                  </button>
                }

                @if (store.canReceive(t)) {
                  <a
                    [routerLink]="['/transferencias/recibir', t.id]"
                    class="px-4 py-1.5 text-xs text-white bg-amber-800 hover:bg-amber-900 font-bold rounded-lg shadow-sm transition-all"
                  >
                    Recibir en Sede
                  </a>
                }
              </div>
            </div>
          }
        </div>
      }

      <!-- Modal de Anulación con Observación Obligatoria (Precision 1) -->
      @if (store.cancelingTransfer(); as canceling) {
        <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm">
          <div class="w-full max-w-md bg-white rounded-2xl p-5 shadow-2xl space-y-4">
            <div class="flex items-center justify-between border-b pb-2">
              <h2 class="text-base font-bold text-gray-900">Anular Transferencia</h2>
              <button (click)="store.closeCancelModal()" class="text-gray-400 hover:text-gray-600 text-lg">✕</button>
            </div>

            <p class="text-xs text-gray-600 leading-relaxed">
              La anulación restaurará inmediatamente el stock en la sede de origen. Esta acción no se puede deshacer.
            </p>

            @if (store.cancelError()) {
              <div class="p-2.5 bg-red-50 border border-red-200 text-red-700 rounded-lg text-xs font-medium">
                {{ store.cancelError() }}
              </div>
            }

            <div>
              <label class="block text-xs font-bold text-gray-800 mb-1">
                Motivo / Observación obligatoria:
              </label>
              <textarea
                rows="3"
                [ngModel]="store.cancelObservation()"
                (ngModelChange)="store.setCancelObservation($event)"
                placeholder="Indica el motivo de la anulación (ej. error en la carga, transporte cancelado)..."
                class="w-full text-xs p-2.5 bg-gray-50 border border-gray-300 rounded-xl focus:ring-2 focus:ring-rose-500 focus:bg-white focus:outline-none"
              ></textarea>
            </div>

            <div class="flex items-center justify-end gap-2 pt-2">
              <button
                type="button"
                (click)="store.closeCancelModal()"
                [disabled]="store.isCanceling()"
                class="px-4 py-2 text-xs font-semibold text-gray-600 hover:bg-gray-100 rounded-xl"
              >
                Cancelar
              </button>
              <button
                type="button"
                (click)="store.confirmCancel()"
                [disabled]="store.isCanceling() || !store.cancelObservation().trim()"
                class="px-5 py-2 text-xs font-bold text-white bg-rose-700 hover:bg-rose-800 disabled:opacity-40 rounded-xl shadow transition-all"
              >
                @if (store.isCanceling()) {
                  Procesando...
                } @else {
                  Confirmar Anulación
                }
              </button>
            </div>
          </div>
        </div>
      }
    </div>
  `
})
export class PendingReceiptsPageComponent implements OnInit {
  readonly store = inject(PendingTransfersStore);
  readonly authStore = inject(AuthStore);

  ngOnInit(): void {
    this.store.loadTransfers();
  }

  selectTab(tab: TransferStatus): void {
    this.store.setStatusTab(tab);
  }

  canCreateTransfer(): boolean {
    const role = this.authStore.role();
    return role === 'dueño' || role === 'administrativo' || role === 'encargado_almacen';
  }
}
