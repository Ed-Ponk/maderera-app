import { Component, EventEmitter, Input, Output } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ReceiveLineItemState } from '../../state/receive-transfer.store';
import { DifferenceReason } from '../../data-access/transfers.models';

@Component({
  selector: 'app-receive-line-card',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="bg-white rounded-xl border p-4 shadow-sm space-y-3"
         [class.border-amber-300]="hasDifference()"
         [class.bg-amber-50]="hasDifference()"
         [class.border-gray-200]="!hasDifference()">
      <!-- Encabezado de la madera -->
      <div class="flex justify-between items-start">
        <div>
          <h3 class="font-bold text-gray-900 text-sm sm:text-base leading-snug">{{ line.variant_name }}</h3>
          <span class="text-xs text-gray-500 font-mono">{{ line.canonical_key }}</span>
        </div>
        @if (canViewCosts && line.unit_cost) {
          <span class="inline-flex items-center px-2 py-0.5 rounded text-xs font-semibold bg-emerald-100 text-emerald-800">
            S/ {{ line.unit_cost }}
          </span>
        }
      </div>

      <!-- Comparativa de Cantidades -->
      <div class="grid grid-cols-2 gap-2 pt-1 border-t border-gray-100 text-xs">
        <div>
          <span class="text-gray-500">Despachado:</span>
          <span class="font-bold text-gray-800 ml-1 text-sm">{{ line.quantity_dispatched }}</span>
        </div>
        <div class="text-right">
          <span class="text-gray-500">Recibido:</span>
          <span class="font-bold text-sm ml-1" [class.text-amber-700]="hasDifference()" [class.text-emerald-700]="!hasDifference()">
            {{ line.quantity_received }}
          </span>
        </div>
      </div>

      <!-- Selector Táctil Mobile-First de Cantidad Recibida -->
      <div class="flex items-center justify-between bg-gray-50 p-2 rounded-lg border border-gray-200">
        <span class="text-xs font-medium text-gray-700">Ajustar recibido:</span>
        <div class="flex items-center space-x-2">
          <button
            type="button"
            (click)="decrement()"
            [disabled]="line.quantity_received <= 0"
            class="w-8 h-8 rounded-full bg-white border border-gray-300 flex items-center justify-center text-base font-bold text-gray-700 active:bg-gray-200 disabled:opacity-40"
          >
            -
          </button>
          <input
            type="number"
            min="0"
            [max]="line.quantity_dispatched"
            [ngModel]="line.quantity_received"
            (ngModelChange)="onQuantityInput($event)"
            class="w-14 text-center font-bold text-sm py-1 bg-white border border-gray-300 rounded focus:ring-1 focus:ring-amber-500"
          />
          <button
            type="button"
            (click)="increment()"
            [disabled]="line.quantity_received >= line.quantity_dispatched"
            class="w-8 h-8 rounded-full bg-white border border-gray-300 flex items-center justify-center text-base font-bold text-gray-700 active:bg-gray-200 disabled:opacity-40"
          >
            +
          </button>
        </div>
      </div>

      <!-- Sección de Diferencia Obligatoria (si quantity_received < quantity_dispatched) -->
      @if (hasDifference()) {
        <div class="p-3 bg-amber-100/70 border border-amber-300 rounded-lg space-y-2.5">
          <div class="flex items-center text-xs font-bold text-amber-900">
            <span>⚠️ Diferencia: {{ differenceCount() }} pieza(s) no recibida(s)</span>
          </div>

          <!-- Selector de Motivo Faltante / Dañado -->
          <div>
            <label class="block text-xs font-semibold text-gray-800 mb-1">
              Motivo de la diferencia (obligatorio):
            </label>
            <div class="grid grid-cols-2 gap-2">
              <button
                type="button"
                (click)="setReason('faltante')"
                [class.bg-amber-600]="line.difference_reason === 'faltante'"
                [class.text-white]="line.difference_reason === 'faltante'"
                [class.bg-white]="line.difference_reason !== 'faltante'"
                [class.text-gray-800]="line.difference_reason !== 'faltante'"
                class="py-1.5 px-3 rounded-lg border border-amber-400 font-semibold text-xs text-center transition-colors"
              >
                Faltante
              </button>
              <button
                type="button"
                (click)="setReason('danado')"
                [class.bg-amber-600]="line.difference_reason === 'danado'"
                [class.text-white]="line.difference_reason === 'danado'"
                [class.bg-white]="line.difference_reason !== 'danado'"
                [class.text-gray-800]="line.difference_reason !== 'danado'"
                class="py-1.5 px-3 rounded-lg border border-amber-400 font-semibold text-xs text-center transition-colors"
              >
                Dañado
              </button>
            </div>
            @if (!line.difference_reason) {
              <p class="text-[11px] text-red-600 font-medium mt-1">Selecciona si faltó o llegó dañado.</p>
            }
          </div>

          <!-- Observación Obligatoria -->
          <div>
            <label class="block text-xs font-semibold text-gray-800 mb-1">
              Detalle u observación (obligatorio):
            </label>
            <textarea
              rows="2"
              [ngModel]="line.difference_observation"
              (ngModelChange)="onObservationInput($event)"
              placeholder="Explica qué ocurrió con las piezas faltantes o dañadas..."
              class="w-full text-xs p-2 bg-white rounded border border-amber-300 focus:ring-2 focus:ring-amber-500 focus:outline-none"
              [class.border-red-400]="!line.difference_observation.trim()"
            ></textarea>
            @if (!line.difference_observation.trim()) {
              <p class="text-[11px] text-red-600 font-medium">La observación es requerida para documentar la discrepancia.</p>
            }
          </div>
        </div>
      }
    </div>
  `
})
export class ReceiveLineCardComponent {
  @Input({ required: true }) line!: ReceiveLineItemState;
  @Input() canViewCosts = false;

  @Output() quantityChange = new EventEmitter<number>();
  @Output() reasonChange = new EventEmitter<DifferenceReason | null>();
  @Output() observationChange = new EventEmitter<string>();

  hasDifference(): boolean {
    return this.line.quantity_received < this.line.quantity_dispatched;
  }

  differenceCount(): number {
    return this.line.quantity_dispatched - this.line.quantity_received;
  }

  increment(): void {
    if (this.line.quantity_received < this.line.quantity_dispatched) {
      this.quantityChange.emit(this.line.quantity_received + 1);
    }
  }

  decrement(): void {
    if (this.line.quantity_received > 0) {
      this.quantityChange.emit(this.line.quantity_received - 1);
    }
  }

  onQuantityInput(val: number): void {
    const parsed = Number(val);
    if (!isNaN(parsed)) {
      this.quantityChange.emit(parsed);
    }
  }

  setReason(reason: DifferenceReason): void {
    this.reasonChange.emit(reason);
  }

  onObservationInput(obs: string): void {
    this.observationChange.emit(obs);
  }
}
