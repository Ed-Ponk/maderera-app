import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { EntryStore } from '../../state/entry.store';
import { SelectedVariantPayload, VariantPickerModalComponent } from '../components/variant-picker-modal.component';

@Component({
  selector: 'app-entry-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, VariantPickerModalComponent],
  providers: [EntryStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-28">
      <!-- Header -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Nuevo Ingreso a Patio</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ entryStore.authStore.activeWarehouse()?.name ?? 'Sin sede' }}</span>
            </p>
          </div>
        </div>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Pantalla de Éxito -->
        @if (entryStore.status() === 'success') {
          <div class="bg-white p-6 rounded-2xl border border-emerald-100 shadow-md text-center space-y-3">
            <div class="text-4xl">✅</div>
            <h2 class="text-lg font-black text-gray-900">¡Ingreso Registrado con Éxito!</h2>
            <p class="text-xs text-gray-600">
              Documento: <span class="font-mono font-bold">{{ entryStore.lastResponse()?.document_id }}</span>
            </p>

            <div class="flex gap-2 justify-center pt-3">
              <button
                (click)="entryStore.resetForm()"
                class="px-4 py-2 bg-amber-700 text-white text-xs font-bold rounded-xl hover:bg-amber-800"
              >
                Registrar Otro Ingreso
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
              <label class="block text-xs font-bold text-gray-700 mb-1">Motivo de Ingreso</label>
              <select
                [ngModel]="entryStore.reasonCode()"
                (ngModelChange)="entryStore.setReasonCode($event)"
                class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
              >
                <option value="compra_aserradero">Compra a Aserradero / Proveedor</option>
                <option value="ingreso_produccion">Ingreso por Producción / Habilitado</option>
                <option value="devolucion_cliente">Devolución de Cliente</option>
              </select>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label class="block text-xs font-bold text-gray-700 mb-1">Proveedor (Opcional)</label>
                <input
                  type="text"
                  [ngModel]="entryStore.supplier()"
                  (ngModelChange)="entryStore.setSupplier($event)"
                  placeholder="Ej. Maderera del Oriente SAC"
                  class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
                />
              </div>

              <div>
                <label class="block text-xs font-bold text-gray-700 mb-1">Guía / Referencia (Opcional)</label>
                <input
                  type="text"
                  [ngModel]="entryStore.referenceText()"
                  (ngModelChange)="entryStore.setReferenceText($event)"
                  placeholder="Ej. GR-001-9874"
                  class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
                />
              </div>
            </div>
          </div>

          <!-- Líneas de Mercadería -->
          <div class="space-y-2.5">
            <div class="flex items-center justify-between">
              <h2 class="text-xs font-black uppercase tracking-wider text-gray-500">
                Partidas ({{ entryStore.totalLinesCount() }})
              </h2>
              <button
                (click)="openPicker()"
                class="px-3 py-1.5 bg-amber-100 text-amber-900 text-xs font-bold rounded-xl hover:bg-amber-200 flex items-center gap-1"
              >
                <span>+</span> Agregar Variante
              </button>
            </div>

            @if (entryStore.lines().length === 0) {
              <div class="p-6 bg-white rounded-2xl border border-dashed border-gray-200 text-center">
                <p class="text-xs text-gray-500 mb-2">No has agregado ninguna variante al ingreso.</p>
                <button (click)="openPicker()" class="text-xs text-amber-800 font-bold underline">
                  Toca aquí para seleccionar del catálogo
                </button>
              </div>
            } @else {
              @for (line of entryStore.lines(); track line.variant_id; let idx = $index) {
                <div class="bg-white p-3.5 rounded-2xl border border-gray-100 shadow-sm space-y-2">
                  <div class="flex items-start justify-between">
                    <div>
                      <h3 class="text-sm font-bold text-gray-900">{{ line.variant_name ?? 'Variante' }}</h3>
                      <div class="text-xs text-gray-500 font-mono">{{ line.canonical_key ?? line.variant_id }}</div>
                    </div>
                    <button (click)="entryStore.removeLine(idx)" class="text-gray-400 hover:text-red-600 p-1">🗑️</button>
                  </div>

                  <div class="flex items-center gap-3 pt-1">
                    <!-- Cantidad Stepper -->
                    <div class="flex items-center gap-1">
                      <button
                        (click)="entryStore.updateLineQuantity(idx, line.quantity - 1)"
                        class="w-7 h-7 rounded-lg bg-gray-100 font-bold text-sm flex items-center justify-center active:scale-95"
                      >
                        -
                      </button>
                      <input
                        type="number"
                        [ngModel]="line.quantity"
                        (ngModelChange)="entryStore.updateLineQuantity(idx, $event)"
                        min="1"
                        class="w-16 text-center text-sm font-bold bg-gray-50 border border-gray-200 rounded-lg py-1 focus:ring-2 focus:ring-amber-600"
                      />
                      <button
                        (click)="entryStore.updateLineQuantity(idx, line.quantity + 1)"
                        class="w-7 h-7 rounded-lg bg-gray-100 font-bold text-sm flex items-center justify-center active:scale-95"
                      >
                        +
                      </button>
                    </div>

                    <!-- Costo Unitario: Oculto terminantemente para Encargado -->
                    @if (entryStore.canInputCost()) {
                      <div class="flex-1">
                        <input
                          type="text"
                          [ngModel]="line.unit_cost"
                          (ngModelChange)="entryStore.updateLineCost(idx, $event)"
                          placeholder="Costo (Opcional)"
                          class="w-full text-xs bg-gray-50 border border-gray-200 rounded-lg px-2.5 py-1.5 focus:ring-2 focus:ring-amber-600"
                        />
                      </div>
                    } @else {
                      <span class="text-[11px] text-gray-400 italic">Costo diferido</span>
                    }
                  </div>
                </div>
              }
            }
          </div>

          <!-- Mensaje de Error -->
          @if (entryStore.errorMessage()) {
            <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
              {{ entryStore.errorMessage() }}
            </div>
          }
        }
      </main>

      <!-- Sticky Footer -->
      @if (entryStore.status() !== 'success') {
        <footer class="fixed bottom-0 inset-x-0 bg-white border-t border-gray-200 p-3 shadow-lg flex items-center justify-between max-w-xl mx-auto z-20">
          <div>
            <div class="text-xs text-gray-500">Total a ingresar:</div>
            <div class="text-sm font-black text-amber-900">
              {{ entryStore.totalLinesCount() }} partidas ({{ entryStore.totalUnitsCount() }} un.)
            </div>
          </div>

          <button
            (click)="entryStore.submitIngress()"
            [disabled]="entryStore.lines().length === 0 || entryStore.status() === 'saving'"
            class="px-5 py-2.5 bg-emerald-700 text-white text-xs font-bold rounded-xl hover:bg-emerald-800 disabled:opacity-50 shadow-md active:scale-95 transition-all"
          >
            {{ entryStore.status() === 'saving' ? 'Guardando...' : 'Confirmar Ingreso' }}
          </button>
        </footer>
      }

      <!-- Modal de Selección de Variantes -->
      @if (showPicker()) {
        <app-variant-picker-modal
          (pick)="onVariantPicked($event)"
          (close)="showPicker.set(false)"
        ></app-variant-picker-modal>
      }
    </div>
  `
})
export class EntryPageComponent {
  readonly entryStore = inject(EntryStore);
  readonly showPicker = signal<boolean>(false);

  openPicker(): void {
    this.showPicker.set(true);
  }

  onVariantPicked(payload: SelectedVariantPayload): void {
    this.entryStore.addLine(payload.id, 1, payload.name, payload.canonical_key);
    this.showPicker.set(false);
  }
}
