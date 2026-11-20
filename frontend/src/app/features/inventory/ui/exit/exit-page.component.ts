import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { ExitStore } from '../../state/exit.store';
import { SelectedVariantPayload, VariantPickerModalComponent } from '../components/variant-picker-modal.component';

@Component({
  selector: 'app-exit-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, VariantPickerModalComponent],
  providers: [ExitStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-28">
      <!-- Header -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Nueva Salida de Almacén</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ exitStore.authStore.activeWarehouse()?.name ?? 'Sin sede' }}</span>
            </p>
          </div>
        </div>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Pantalla de Éxito -->
        @if (exitStore.status() === 'success') {
          <div class="bg-white p-6 rounded-2xl border border-emerald-100 shadow-md text-center space-y-3">
            <div class="text-4xl">📦</div>
            <h2 class="text-lg font-black text-gray-900">¡Salida Registrada con Éxito!</h2>
            <p class="text-xs text-gray-600">
              Documento: <span class="font-mono font-bold">{{ exitStore.lastResponse()?.document_id }}</span>
            </p>

            <div class="flex gap-2 justify-center pt-3">
              <button
                (click)="exitStore.resetForm()"
                class="px-4 py-2 bg-amber-700 text-white text-xs font-bold rounded-xl hover:bg-amber-800"
              >
                Registrar Otra Salida
              </button>
              <a
                routerLink="/inventario/stock"
                class="px-4 py-2 bg-gray-100 text-gray-700 text-xs font-bold rounded-xl hover:bg-gray-200"
              >
                Ir a Stock
              </a>
            </div>
          </div>
        } @else {
          <!-- Datos de Cabecera -->
          <div class="bg-white p-4 rounded-2xl border border-gray-100 shadow-sm space-y-3">
            <div>
              <label class="block text-xs font-bold text-gray-700 mb-1">Motivo de Salida *</label>
              <select
                [ngModel]="exitStore.reasonCode()"
                (ngModelChange)="exitStore.setReasonCode($event)"
                class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
              >
                <option value="venta_mostrador">Venta Directa / Mostrador</option>
                <option value="despacho_obra">Despacho a Obra</option>
                <option value="merma_calidad">Merma / Descarte por Calidad</option>
                <option value="consumo_interno">Consumo Interno</option>
              </select>
            </div>

            <div>
              <label class="block text-xs font-bold text-gray-700 mb-1">Referencia Libre (Cliente / N° Boleta / Factura)</label>
              <input
                type="text"
                [ngModel]="exitStore.referenceText()"
                (ngModelChange)="exitStore.setReferenceText($event)"
                placeholder="Ej. Cliente Juan Pérez - BV 001-234"
                class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
              />
            </div>

            <div>
              <label class="block text-xs font-bold text-gray-700 mb-1">
                Observaciones
                @if (exitStore.requiresObservation()) {
                  <span class="text-red-600 font-bold">* (Obligatoria por saldo negativo)</span>
                } @else {
                  <span class="text-gray-400 font-normal">(Opcional)</span>
                }
              </label>
              <textarea
                [ngModel]="exitStore.observations()"
                (ngModelChange)="exitStore.setObservations($event)"
                rows="2"
                placeholder="Observación del despacho..."
                class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
                [class.border-red-300]="exitStore.requiresObservation() && !exitStore.observations().trim()"
              ></textarea>
            </div>
          </div>

          <!-- Líneas de Salida -->
          <div class="space-y-2.5">
            <div class="flex items-center justify-between">
              <h2 class="text-xs font-black uppercase tracking-wider text-gray-500">
                Líneas de Salida ({{ exitStore.lines().length }})
              </h2>
              <button
                (click)="openPicker()"
                class="px-3 py-1.5 bg-rose-100 text-rose-900 text-xs font-bold rounded-xl hover:bg-rose-200 flex items-center gap-1"
              >
                <span>+</span> Agregar Variante
              </button>
            </div>

            @if (exitStore.lines().length === 0) {
              <div class="p-6 bg-white rounded-2xl border border-dashed border-gray-200 text-center">
                <p class="text-xs text-gray-500 mb-2">No has agregado variantes a la salida.</p>
                <button (click)="openPicker()" class="text-xs text-rose-800 font-bold underline">
                  Toca aquí para seleccionar variante
                </button>
              </div>
            } @else {
              @for (line of exitStore.lines(); track line.variant_id; let idx = $index) {
                @let projected = (line.current_stock ?? 0) - line.quantity;
                <div class="bg-white p-3.5 rounded-2xl border border-gray-100 shadow-sm space-y-2">
                  <div class="flex items-start justify-between">
                    <div>
                      <h3 class="text-sm font-bold text-gray-900">{{ line.variant_name ?? 'Variante' }}</h3>
                      <div class="text-xs text-gray-500 font-mono">{{ line.canonical_key ?? line.variant_id }}</div>
                    </div>
                    <button (click)="exitStore.removeLine(idx)" class="text-gray-400 hover:text-red-600 p-1">🗑️</button>
                  </div>

                  <div class="flex items-center justify-between pt-1 text-xs">
                    <div class="flex items-center gap-1">
                      <span class="text-gray-500">Cant:</span>
                      <button
                        (click)="exitStore.updateLineQuantity(idx, line.quantity - 1)"
                        class="w-6 h-6 rounded bg-gray-100 font-bold flex items-center justify-center active:scale-95"
                      >
                        -
                      </button>
                      <input
                        type="number"
                        [ngModel]="line.quantity"
                        (ngModelChange)="exitStore.updateLineQuantity(idx, $event)"
                        min="1"
                        class="w-14 text-center font-bold bg-gray-50 border border-gray-200 rounded py-0.5"
                      />
                      <button
                        (click)="exitStore.updateLineQuantity(idx, line.quantity + 1)"
                        class="w-6 h-6 rounded bg-gray-100 font-bold flex items-center justify-center active:scale-95"
                      >
                        +
                      </button>
                    </div>

                    <div class="text-right">
                      <span class="text-gray-400 text-[11px] block">Stock actual: {{ line.current_stock ?? 0 }}</span>
                      <span
                        class="font-black text-xs"
                        [class.text-red-600]="projected < 0"
                        [class.text-emerald-700]="projected >= 0"
                      >
                        Saldo después: {{ projected }}
                      </span>
                    </div>
                  </div>
                </div>
              }
            }
          </div>

          <!-- Banner de Bloqueo por Rol Encargado -->
          @if (exitStore.isBlockedByNegativeStockRole()) {
            <div class="p-3.5 bg-red-100 border border-red-300 rounded-2xl text-xs text-red-900 space-y-1">
              <div class="font-black flex items-center gap-1">⛔ Salida sin stock bloqueada</div>
              <p>
                Tu rol (Encargado de almacén) no tiene permiso para registrar salidas que dejen el stock en negativo.
                Solicita a Ventas o a un Administrador registrar esta salida.
              </p>
            </div>
          }

          <!-- Mensaje de Error General -->
          @if (exitStore.errorMessage()) {
            <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
              {{ exitStore.errorMessage() }}
            </div>
          }
        }
      </main>

      <!-- Sticky Footer -->
      @if (exitStore.status() !== 'success') {
        <footer class="fixed bottom-0 inset-x-0 bg-white border-t border-gray-200 p-3 shadow-lg flex items-center justify-between max-w-xl mx-auto z-20">
          <div>
            <div class="text-xs text-gray-500">Total a retirar:</div>
            <div class="text-sm font-black text-rose-900">
              {{ exitStore.lines().length }} partidas
            </div>
          </div>

          <button
            (click)="exitStore.submitExit()"
            [disabled]="!exitStore.isFormValid() || exitStore.status() === 'saving'"
            class="px-5 py-2.5 bg-rose-700 text-white text-xs font-bold rounded-xl hover:bg-rose-800 disabled:opacity-40 shadow-md active:scale-95 transition-all"
          >
            {{ exitStore.status() === 'saving' ? 'Guardando...' : 'Confirmar Salida' }}
          </button>
        </footer>
      }

      @if (showPicker()) {
        <app-variant-picker-modal
          (pick)="onVariantPicked($event)"
          (close)="showPicker.set(false)"
        ></app-variant-picker-modal>
      }
    </div>
  `
})
export class ExitPageComponent {
  readonly exitStore = inject(ExitStore);
  readonly showPicker = signal<boolean>(false);

  openPicker(): void {
    this.showPicker.set(true);
  }

  onVariantPicked(payload: SelectedVariantPayload): void {
    // Al seleccionar variante, podemos consultar el stock de esa variante en la sede activa
    this.exitStore.addLine(payload.id, 1, 0, payload.name, payload.canonical_key);
    this.showPicker.set(false);
  }
}
