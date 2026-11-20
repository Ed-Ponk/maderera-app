import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { AdjustmentStore } from '../../state/adjustment.store';
import { SelectedVariantPayload, VariantPickerModalComponent } from '../components/variant-picker-modal.component';

@Component({
  selector: 'app-adjustment-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, VariantPickerModalComponent],
  providers: [AdjustmentStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-28">
      <!-- Header -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Ajuste de Inventario</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ adjustmentStore.authStore.activeWarehouse()?.name ?? 'Sin sede' }}</span>
            </p>
          </div>
        </div>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Pantalla de Éxito -->
        @if (adjustmentStore.status() === 'success') {
          <div class="bg-white p-6 rounded-2xl border border-emerald-100 shadow-md text-center space-y-3">
            <div class="text-4xl">⚖️</div>
            <h2 class="text-lg font-black text-gray-900">¡Ajuste Registrado con Éxito!</h2>
            <p class="text-xs text-gray-600">
              Documento: <span class="font-mono font-bold">{{ adjustmentStore.lastResponse()?.document_id }}</span>
            </p>

            <div class="flex gap-2 justify-center pt-3">
              <button
                (click)="adjustmentStore.resetForm()"
                class="px-4 py-2 bg-amber-700 text-white text-xs font-bold rounded-xl hover:bg-amber-800"
              >
                Registrar Otro Ajuste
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
              <label class="block text-xs font-bold text-gray-700 mb-1">Motivo de Ajuste *</label>
              <select
                [ngModel]="adjustmentStore.reasonCode()"
                (ngModelChange)="adjustmentStore.setReasonCode($event)"
                class="w-full px-3 py-2 text-sm bg-gray-50 rounded-xl border border-gray-200 focus:bg-white focus:ring-2 focus:ring-amber-600 focus:outline-none"
              >
                <option value="conteo_fisico">Conteo Físico / Inventario Cíclico</option>
                <option value="merma">Merma / Desmedro</option>
                <option value="deterioro">Deterioro / Humedad / Rajadura</option>
                <option value="correccion">Corrección de Saldo</option>
                <option value="sobrante">Sobrante Hallado en Patio</option>
              </select>
            </div>

            <div>
              <label class="block text-xs font-bold text-gray-700 mb-1">Referencia / Acta (Opcional)</label>
              <input
                type="text"
                [ngModel]="adjustmentStore.referenceText()"
                (ngModelChange)="adjustmentStore.setReferenceText($event)"
                placeholder="Ej. ACTA-CONTEO-004"
                class="w-full px-3 py-2 text-sm bg-gray-50 rounded-xl border border-gray-200 focus:bg-white focus:ring-2 focus:ring-amber-600 focus:outline-none"
              />
            </div>

            <div>
              <label class="block text-xs font-bold text-gray-700 mb-1">
                Observaciones / Justificación <span class="text-rose-600">* Obligatorio</span>
              </label>
              <textarea
                [ngModel]="adjustmentStore.observations()"
                (ngModelChange)="adjustmentStore.setObservations($event)"
                rows="2"
                placeholder="Detalla obligatoriamente la causa técnica o física del ajuste..."
                class="w-full px-3 py-2 text-sm bg-gray-50 rounded-xl border border-gray-200 focus:bg-white focus:ring-2 focus:ring-amber-600 focus:outline-none"
              ></textarea>
            </div>
          </div>

          <!-- Líneas de Ajuste -->
          <div class="space-y-3">
            <div class="flex items-center justify-between">
              <h2 class="text-xs font-black uppercase tracking-wider text-gray-500">Partidas de Ajuste</h2>
              <button
                type="button"
                (click)="openPicker()"
                class="px-3 py-1.5 bg-amber-700 text-white text-xs font-bold rounded-xl hover:bg-amber-800 shadow-sm flex items-center gap-1 active:scale-95"
              >
                <span>+</span> Agregar Madera
              </button>
            </div>

            @if (adjustmentStore.lines().length === 0) {
              <div class="bg-white border-2 border-dashed border-gray-200 rounded-2xl p-8 text-center space-y-2">
                <div class="text-3xl text-gray-300">⚖️</div>
                <p class="text-xs text-gray-500 font-medium">No has añadido maderas para ajustar.</p>
                <button
                  (click)="openPicker()"
                  class="text-xs text-amber-700 font-bold hover:underline"
                >
                  Toca aquí para seleccionar una del catálogo
                </button>
              </div>
            }

            @for (line of adjustmentStore.lines(); track line.variant_id; let idx = $index) {
              <div class="bg-white p-3.5 rounded-2xl border border-gray-200 shadow-sm space-y-2">
                <div class="flex items-start justify-between">
                  <div>
                    <div class="text-sm font-bold text-gray-900">{{ line.variant_name ?? 'Madera' }}</div>
                    <div class="text-xs font-mono text-gray-500">{{ line.canonical_key ?? line.variant_id }}</div>
                  </div>
                  <button
                    (click)="adjustmentStore.removeLine(idx)"
                    class="text-gray-400 hover:text-red-600 p-1 rounded-lg"
                    title="Eliminar partida"
                  >
                    ✕
                  </button>
                </div>

                <div class="pt-2 border-t border-gray-100 flex items-center justify-between gap-3">
                  <div class="flex items-center gap-1.5">
                    <span class="text-xs font-medium text-gray-600">Tipo:</span>
                    <button
                      type="button"
                      (click)="toggleSign(idx, line.quantity_delta)"
                      [class.bg-emerald-100]="line.quantity_delta > 0"
                      [class.text-emerald-800]="line.quantity_delta > 0"
                      [class.bg-rose-100]="line.quantity_delta < 0"
                      [class.text-rose-800]="line.quantity_delta < 0"
                      class="px-2.5 py-1 text-xs font-bold rounded-lg transition-all"
                    >
                      {{ line.quantity_delta >= 0 ? '+ Ingreso (+)' : '- Salida (-)' }}
                    </button>
                  </div>

                  <div class="flex items-center gap-2">
                    <label class="text-xs text-gray-500">Magnitud:</label>
                    <input
                      type="number"
                      [value]="getAbsoluteDelta(line.quantity_delta)"
                      (input)="onAbsoluteDeltaInput(idx, line.quantity_delta, $event)"
                      min="1"
                      step="1"
                      class="w-20 px-2 py-1 text-right text-sm font-bold border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-amber-600"
                    />
                    <span class="text-xs text-gray-400">pz</span>
                  </div>
                </div>

                <div class="text-right text-xs">
                  Delta resultante:
                  <span
                    class="font-mono font-bold"
                    [class.text-emerald-700]="line.quantity_delta > 0"
                    [class.text-rose-700]="line.quantity_delta < 0"
                  >
                    {{ line.quantity_delta > 0 ? '+' : '' }}{{ line.quantity_delta }} piezas
                  </span>
                </div>
              </div>
            }
          </div>

          <!-- Mensaje de Error General -->
          @if (adjustmentStore.errorMessage()) {
            <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
              {{ adjustmentStore.errorMessage() }}
            </div>
          }
        }
      </main>

      <!-- Sticky Footer -->
      @if (adjustmentStore.status() !== 'success') {
        <footer class="fixed bottom-0 inset-x-0 bg-white border-t border-gray-200 p-3 shadow-lg flex items-center justify-between max-w-xl mx-auto z-20">
          <div>
            <div class="text-xs text-gray-500">Partidas a ajustar:</div>
            <div class="text-sm font-black text-amber-900">
              {{ adjustmentStore.lines().length }} maderas
            </div>
          </div>

          <button
            (click)="adjustmentStore.submitAdjustment()"
            [disabled]="!adjustmentStore.isFormValid() || adjustmentStore.status() === 'saving'"
            class="px-5 py-2.5 bg-amber-800 text-white text-xs font-bold rounded-xl hover:bg-amber-900 disabled:opacity-40 shadow-md active:scale-95 transition-all"
          >
            {{ adjustmentStore.status() === 'saving' ? 'Guardando...' : 'Confirmar Ajuste' }}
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
export class AdjustmentPageComponent {
  readonly adjustmentStore = inject(AdjustmentStore);
  readonly showPicker = signal<boolean>(false);

  openPicker(): void {
    this.showPicker.set(true);
  }

  onVariantPicked(payload: SelectedVariantPayload): void {
    this.adjustmentStore.addLine(payload.id, 1, 0, payload.name, payload.canonical_key);
    this.showPicker.set(false);
  }

  getAbsoluteDelta(delta: number): number {
    return Math.abs(delta) || 1;
  }

  toggleSign(index: number, currentDelta: number): void {
    const abs = Math.abs(currentDelta) || 1;
    const newDelta = currentDelta >= 0 ? -abs : abs;
    this.adjustmentStore.updateLineDelta(index, newDelta);
  }

  onAbsoluteDeltaInput(index: number, currentDelta: number, event: Event): void {
    const val = parseInt((event.target as HTMLInputElement).value, 10);
    const abs = isNaN(val) || val <= 0 ? 1 : val;
    const sign = currentDelta < 0 ? -1 : 1;
    this.adjustmentStore.updateLineDelta(index, abs * sign);
  }
}
