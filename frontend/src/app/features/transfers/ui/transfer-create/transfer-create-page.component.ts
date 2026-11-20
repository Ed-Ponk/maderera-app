import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { TransferCreateStore } from '../../state/transfer-create.store';
import {
  SelectedVariantPayload,
  TransferVariantPickerModalComponent
} from '../components/variant-picker-modal.component';

@Component({
  selector: 'app-transfer-create-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, TransferVariantPickerModalComponent],
  template: `
    <div class="max-w-2xl mx-auto p-4 space-y-4 pb-24">
      <!-- Encabezado con retroceso -->
      <div class="flex items-center space-x-2 border-b pb-3 border-gray-200">
        <a routerLink="/transferencias/pendientes" class="p-2 -ml-2 text-gray-500 hover:text-gray-900 text-lg">←</a>
        <div>
          <h1 class="text-lg font-bold text-gray-900 leading-tight">Despachar Transferencia</h1>
          <p class="text-xs text-gray-500">Envío de maderas hacia otra sede de la empresa</p>
        </div>
      </div>

      <!-- Alertas -->
      @if (store.errorMessage()) {
        <div class="p-3 bg-red-50 border border-red-200 text-red-700 rounded-xl text-xs font-medium">
          {{ store.errorMessage() }}
        </div>
      }
      @if (store.isSuccess()) {
        <div class="p-4 bg-emerald-50 border border-emerald-200 text-emerald-800 rounded-xl text-sm font-bold text-center">
          ✓ Transferencia despachada con éxito. Redirigiendo a pendientes...
        </div>
      }

      <!-- Sedes: Origen y Destino -->
      <div class="bg-white rounded-xl border border-gray-200 p-4 shadow-sm space-y-3">
        <h2 class="text-xs font-bold text-gray-800 uppercase tracking-wider">Configuración de Ruta</h2>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
          <!-- Sede Origen (Fija: Sede Activa) -->
          <div>
            <label class="block text-gray-600 font-semibold mb-1">Sede Origen (Despacho):</label>
            <div class="p-2.5 bg-gray-100 rounded-xl font-bold text-gray-800 border border-gray-200">
              📍 {{ store.originWarehouse()?.name || 'Sede no seleccionada' }}
            </div>
          </div>

          <!-- Sede Destino -->
          <div>
            <label class="block text-gray-600 font-semibold mb-1">Sede Destino (Recepción):</label>
            <select
              [ngModel]="store.destinationWarehouseId()"
              (ngModelChange)="store.setDestinationWarehouse($event)"
              class="w-full p-2.5 bg-gray-50 rounded-xl font-medium text-gray-800 border border-gray-300 focus:ring-2 focus:ring-amber-600 focus:bg-white focus:outline-none"
            >
              <option value="" disabled selected>Selecciona sede destino...</option>
              @for (wh of store.availableDestinationWarehouses(); track wh.id) {
                <option [value]="wh.id">📍 {{ wh.name }}</option>
              }
            </select>
          </div>
        </div>
      </div>

      <!-- Lista de Maderas a Despachar -->
      <div class="bg-white rounded-xl border border-gray-200 p-4 shadow-sm space-y-3">
        <div class="flex items-center justify-between">
          <h2 class="text-xs font-bold text-gray-800 uppercase tracking-wider">
            Maderas a Transferir ({{ store.lines().length }})
          </h2>
          <button
            type="button"
            (click)="showPicker.set(true)"
            class="px-3 py-1.5 text-xs bg-amber-100 text-amber-900 font-bold rounded-lg hover:bg-amber-200 transition-colors"
          >
            + Añadir Madera
          </button>
        </div>

        @if (store.lines().length === 0) {
          <div class="py-8 text-center border-2 border-dashed border-gray-200 rounded-xl text-xs text-gray-400">
            No has agregado ninguna madera. Toca en "+ Añadir Madera" para seleccionar del catálogo.
          </div>
        } @else {
          <div class="space-y-2">
            @for (line of store.lines(); track line.variant_id; let i = $index) {
              <div class="flex items-center justify-between p-3 bg-gray-50 rounded-xl border border-gray-200">
                <div class="min-w-0 pr-2">
                  <div class="text-xs font-bold text-gray-900 truncate">{{ line.variant_name }}</div>
                  <div class="text-[11px] text-gray-500 font-mono">{{ line.canonical_key }}</div>
                </div>

                <div class="flex items-center space-x-2 shrink-0">
                  <input
                    type="number"
                    min="1"
                    [ngModel]="line.quantity"
                    (ngModelChange)="store.updateLineQuantity(i, $event)"
                    class="w-16 p-1.5 text-center text-xs font-bold bg-white border border-gray-300 rounded-lg focus:ring-1 focus:ring-amber-500"
                  />
                  <button
                    type="button"
                    (click)="store.removeLine(i)"
                    class="p-1.5 text-rose-600 hover:text-rose-800 text-sm font-bold"
                    title="Eliminar línea"
                  >
                    ✕
                  </button>
                </div>
              </div>
            }
          </div>
        }
      </div>

      <!-- Barra de Envío Inferior Mobile-First -->
      <div class="fixed bottom-0 left-0 right-0 p-4 bg-white/95 backdrop-blur-md border-t border-gray-200 shadow-lg z-40">
        <div class="max-w-2xl mx-auto flex items-center justify-between gap-3">
          <div class="text-xs text-gray-500 font-medium">
            Total líneas: <strong class="text-gray-900">{{ store.lines().length }}</strong>
          </div>

          <button
            type="button"
            (click)="store.submitDispatch()"
            [disabled]="!store.canSubmit() || store.isSubmitting()"
            class="px-6 py-3 rounded-xl bg-amber-800 hover:bg-amber-900 disabled:opacity-40 text-white font-bold text-sm shadow-md transition-all active:scale-95"
          >
            @if (store.isSubmitting()) {
              Despachando...
            } @else {
              Confirmar Despacho
            }
          </button>
        </div>
      </div>

      <!-- Modal Selector de Maderas -->
      @if (showPicker()) {
        <app-transfer-variant-picker-modal
          (pick)="onVariantPicked($event)"
          (close)="showPicker.set(false)"
        ></app-transfer-variant-picker-modal>
      }
    </div>
  `
})
export class TransferCreatePageComponent {
  readonly store = inject(TransferCreateStore);
  readonly showPicker = signal<boolean>(false);

  onVariantPicked(payload: SelectedVariantPayload): void {
    this.store.addLine(payload.id, payload.name, payload.canonical_key, 1);
    this.showPicker.set(false);
  }
}
