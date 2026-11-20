import { Component, EventEmitter, Input, Output, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

@Component({
  selector: 'app-revert-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm">
      <div class="w-full max-w-md bg-white rounded-2xl p-5 shadow-2xl">
        <div class="flex items-center justify-between pb-3 border-b border-gray-100">
          <h2 class="text-base font-bold text-gray-900">Revertir Movimiento Completo</h2>
          <button (click)="close.emit()" class="text-gray-400 hover:text-gray-600 p-1">✕</button>
        </div>

        <p class="text-xs text-gray-600 my-3">
          Esta acción creará un documento de reversión estricto e invertirá todos los deltas de stock.
          No se puede deshacer.
        </p>

        <div class="space-y-3">
          <div>
            <label class="block text-xs font-bold text-gray-700 mb-1">Motivo de Anulación *</label>
            <select
              [(ngModel)]="reasonCode"
              class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
            >
              <option value="anulacion_error">Error de digitación / administrativo</option>
              <option value="rechazo_calidad">Rechazo de mercadería / calidad</option>
              <option value="devolucion_cliente">Devolución de cliente</option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-bold text-gray-700 mb-1">Observación Obligatoria *</label>
            <textarea
              [(ngModel)]="observations"
              rows="3"
              placeholder="Explica el motivo de la anulación..."
              class="w-full px-3 py-2 text-sm bg-gray-50 border border-gray-200 rounded-xl focus:ring-2 focus:ring-amber-600 focus:outline-none"
            ></textarea>
          </div>
        </div>

        @if (errorMessage) {
          <div class="mt-3 p-2.5 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
            {{ errorMessage }}
          </div>
        }

        <div class="flex gap-2 justify-end mt-5 pt-3 border-t border-gray-100">
          <button
            (click)="close.emit()"
            [disabled]="isSaving"
            class="px-4 py-2 text-xs font-bold text-gray-600 hover:bg-gray-100 rounded-xl"
          >
            Cancelar
          </button>
          <button
            (click)="onConfirm()"
            [disabled]="!isValid() || isSaving"
            class="px-4 py-2 text-xs font-bold text-white bg-red-600 hover:bg-red-700 disabled:opacity-50 rounded-xl shadow-sm"
          >
            {{ isSaving ? 'Revirtiendo...' : 'Confirmar Reversión' }}
          </button>
        </div>
      </div>
    </div>
  `
})
export class RevertModalComponent {
  @Input() documentId = '';
  @Input() isSaving = false;
  @Input() errorMessage: string | null = null;
  @Output() confirm = new EventEmitter<{ reasonCode: string; observations: string }>();
  @Output() close = new EventEmitter<void>();

  reasonCode = 'anulacion_error';
  observations = '';

  isValid(): boolean {
    return !!this.documentId && !!this.reasonCode && this.observations.trim().length > 0;
  }

  onConfirm(): void {
    if (this.isValid()) {
      this.confirm.emit({
        reasonCode: this.reasonCode,
        observations: this.observations.trim()
      });
    }
  }
}
