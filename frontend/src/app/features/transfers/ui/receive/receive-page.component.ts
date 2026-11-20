import { Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterModule } from '@angular/router';
import { ReceiveTransferStore } from '../../state/receive-transfer.store';
import { ReceiveLineCardComponent } from './receive-line-card.component';
import { AuthStore } from '../../../../core/state/auth.store';
import { DifferenceReason } from '../../data-access/transfers.models';

@Component({
  selector: 'app-receive-page',
  standalone: true,
  imports: [CommonModule, RouterModule, ReceiveLineCardComponent],
  template: `
    <div class="max-w-2xl mx-auto p-4 space-y-5 pb-24">
      <!-- Encabezado con retroceso -->
      <div class="flex items-center justify-between border-b pb-3 border-gray-200">
        <div class="flex items-center space-x-2">
          <a routerLink="/transferencias/pendientes" class="p-2 -ml-2 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-lg font-bold text-gray-900 leading-tight">Recepción de Mercadería</h1>
            <p class="text-xs text-gray-500">Verifica físicamente cada pieza recibida</p>
          </div>
        </div>
        <span class="inline-flex items-center px-2.5 py-1 rounded-full text-xs font-semibold bg-blue-100 text-blue-800">
          En Tránsito
        </span>
      </div>

      <!-- Alertas -->
      @if (store.errorMessage()) {
        <div class="p-3 bg-red-50 border border-red-200 text-red-700 rounded-xl text-xs font-medium">
          {{ store.errorMessage() }}
        </div>
      }

      @if (store.isSuccess()) {
        <div class="p-4 bg-emerald-50 border border-emerald-200 text-emerald-800 rounded-xl text-sm font-bold text-center">
          ✓ Recepción completada exitosamente. Redirigiendo...
        </div>
      }

      @if (store.isLoading()) {
        <div class="py-12 text-center text-sm text-gray-400">Cargando datos de la transferencia...</div>
      } @else {
        @if (store.transfer(); as t) {
          <!-- Tarjeta de Información General -->
          <div class="bg-gray-50 rounded-xl p-3 border border-gray-200 grid grid-cols-2 gap-2 text-xs">
            <div>
              <span class="text-gray-500 block">Origen:</span>
              <span class="font-bold text-gray-800">Sede Origen ({{ t.origin_warehouse_id.substring(0, 8) }})</span>
            </div>
            <div>
              <span class="text-gray-500 block">Destino:</span>
              <span class="font-bold text-gray-800">Sede Destino ({{ t.destination_warehouse_id.substring(0, 8) }})</span>
            </div>
            <div class="col-span-2 pt-1 border-t border-gray-200/60">
              <span class="text-gray-500">Despachado el:</span>
              <span class="text-gray-700 ml-1 font-mono">{{ t.dispatched_at | date:'dd/MM/yyyy HH:mm' }}</span>
            </div>
          </div>

          <!-- Lista de Líneas -->
          <div class="space-y-3">
            <div class="flex justify-between items-center text-xs font-semibold text-gray-600">
              <span>Maderas a recibir ({{ store.lines().length }})</span>
              @if (store.hasDifferences()) {
                <span class="text-amber-700 font-bold">Con discrepancias reportadas</span>
              }
            </div>

            @for (line of store.lines(); track line.transfer_line_id) {
              <app-receive-line-card
                [line]="line"
                [canViewCosts]="authStore.canViewCosts()"
                (quantityChange)="onQuantityChange(line.transfer_line_id, $event)"
                (reasonChange)="onReasonChange(line.transfer_line_id, $event)"
                (observationChange)="onObservationChange(line.transfer_line_id, $event)"
              ></app-receive-line-card>
            }
          </div>

          <!-- Barra Fija Inferior Mobile-First para Confirmación -->
          <div class="fixed bottom-0 left-0 right-0 p-4 bg-white/95 backdrop-blur-md border-t border-gray-200 shadow-lg z-40">
            <div class="max-w-2xl mx-auto flex items-center justify-between gap-3">
              <div class="text-xs">
                @if (!store.canConfirm()) {
                  <span class="text-red-600 font-semibold block leading-tight">
                    Requiere motivo y observación en maderas incompletas
                  </span>
                } @else {
                  <span class="text-emerald-700 font-semibold block leading-tight">
                    Listo para registrar entrada
                  </span>
                }
              </div>

              <button
                type="button"
                (click)="store.confirmReceipt()"
                [disabled]="!store.canConfirm() || store.isSubmitting()"
                class="px-6 py-3 rounded-xl bg-amber-800 hover:bg-amber-900 disabled:opacity-40 text-white font-bold text-sm shadow-md transition-all active:scale-95 whitespace-nowrap"
              >
                @if (store.isSubmitting()) {
                  Procesando...
                } @else {
                  Confirmar Recepción
                }
              </button>
            </div>
          </div>
        }
      }
    </div>
  `
})
export class ReceivePageComponent implements OnInit {
  readonly store = inject(ReceiveTransferStore);
  readonly authStore = inject(AuthStore);
  private readonly route = inject(ActivatedRoute);

  ngOnInit(): void {
    const id = this.route.snapshot.paramMap.get('id');
    if (id) {
      this.store.loadTransfer(id);
    }
  }

  onQuantityChange(lineId: string, qty: number): void {
    this.store.updateQuantityReceived(lineId, qty);
  }

  onReasonChange(lineId: string, reason: DifferenceReason | null): void {
    this.store.updateDifferenceReason(lineId, reason);
  }

  onObservationChange(lineId: string, obs: string): void {
    this.store.updateDifferenceObservation(lineId, obs);
  }
}
