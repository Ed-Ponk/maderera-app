import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { CutStore, calculateTablonPT, calculateTriplayAreaM2 } from '../../state/cut.store';
import { AuthStore } from '../../../../core/state/auth.store';
import {
  SelectedVariantPayload,
  VariantPickerModalComponent
} from '../components/variant-picker-modal.component';
import { QuickVariantModalComponent } from './quick-variant-modal.component';

@Component({
    selector: 'app-cut-page',
    imports: [
        CommonModule,
        FormsModule,
        RouterModule,
        VariantPickerModalComponent,
        QuickVariantModalComponent
    ],
    template: `
    <div class="max-w-2xl mx-auto p-4 space-y-4 pb-28">
      <!-- Encabezado con retroceso -->
      <div class="flex items-center space-x-2 border-b pb-3 border-gray-200">
        <a routerLink="/inventario/stock" class="p-2 -ml-2 text-gray-500 hover:text-gray-900 text-lg">←</a>
        <div>
          <h1 class="text-lg font-bold text-gray-900 leading-tight">Corte de Piezas</h1>
          <p class="text-xs text-gray-500">
            Transformación atómica en sede <strong class="text-gray-800">{{ authStore.activeWarehouse()?.name }}</strong>
          </p>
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
          ✓ Corte registrado exitosamente. Stock actualizado.
        </div>
      }

      <!-- 1. Pieza Original (Madre) -->
      <div class="bg-white rounded-xl border border-gray-200 p-4 shadow-sm space-y-3">
        <div class="flex items-center justify-between">
          <h2 class="text-xs font-bold text-gray-800 uppercase tracking-wider">
            1. Pieza Original (1 Unidad)
          </h2>
          <button
            type="button"
            (click)="showOriginalPicker.set(true)"
            class="px-3 py-1.5 text-xs bg-amber-100 text-amber-900 font-bold rounded-lg hover:bg-amber-200 transition-colors"
          >
            {{ store.originalVariant() ? 'Cambiar Pieza' : 'Seleccionar Pieza' }}
          </button>
        </div>

        @if (!store.originalVariant()) {
          <div class="py-6 text-center border-2 border-dashed border-gray-200 rounded-xl text-xs text-gray-400">
            Selecciona la pieza de madera o tablero que vas a aserrar/cortar.
          </div>
        } @else {
          <div class="p-3 bg-amber-50/70 border border-amber-200 rounded-xl space-y-2">
            <div class="flex justify-between items-start">
              <div>
                <div class="font-bold text-gray-900 text-sm">{{ store.originalVariant()?.name }}</div>
                <div class="text-xs font-mono text-gray-500">{{ store.originalVariant()?.canonical_key }}</div>
              </div>
              <div class="text-right">
                <span class="text-[11px] text-gray-500 block">Medida original:</span>
                <span class="text-sm font-mono font-bold text-amber-950">
                  {{ store.originalMeasure() | number:'1.2-4' }} {{ store.unitLabel() }}
                </span>
              </div>
            </div>

            <div class="pt-2 border-t border-amber-200 flex items-center justify-between text-xs">
              <span class="text-gray-600">
                Stock actual en sede:
                @if (store.isLoadingStock()) {
                  <span class="text-gray-400">Consultando...</span>
                } @else {
                  <strong class="text-gray-900 ml-1">{{ store.originalStock() }} pieza(s)</strong>
                }
              </span>

              @if (store.originalStock() < 1 && !store.isLoadingStock()) {
                <span class="text-red-600 font-bold">⚠️ Sin stock en sede</span>
              }
            </div>
          </div>
        }
      </div>

      <!-- 2. Retazos Obtenidos -->
      @if (store.originalVariant()) {
        <div class="bg-white rounded-xl border border-gray-200 p-4 shadow-sm space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="text-xs font-bold text-gray-800 uppercase tracking-wider">
              2. Retazos Obtenidos ({{ store.pieces().length }})
            </h2>

            <div class="flex items-center gap-2">
              <button
                type="button"
                (click)="showPiecePicker.set(true)"
                class="px-2.5 py-1.5 text-xs bg-gray-100 hover:bg-gray-200 text-gray-800 font-semibold rounded-lg transition-colors"
              >
                + Elegir del Catálogo
              </button>
              <button
                type="button"
                (click)="showQuickModal.set(true)"
                class="px-2.5 py-1.5 text-xs bg-amber-800 hover:bg-amber-900 text-white font-bold rounded-lg shadow-sm transition-colors"
              >
                + Medida Nueva
              </button>
            </div>
          </div>

          @if (store.pieces().length === 0) {
            <div class="py-6 text-center border-2 border-dashed border-gray-200 rounded-xl text-xs text-gray-400">
              Añade los retazos resultantes del corte usando los botones superiores.
            </div>
          } @else {
            <div class="space-y-2">
              @for (p of store.pieces(); track p.variant.id; let i = $index) {
                <div class="p-3 bg-gray-50 border border-gray-200 rounded-xl flex items-center justify-between gap-2">
                  <div class="min-w-0 flex-1">
                    <div class="text-xs font-bold text-gray-900 truncate">{{ p.variant.name }}</div>
                    <div class="text-[11px] text-gray-500 font-mono">
                      {{ getPieceUnitMeasure(p.variant) | number:'1.2-4' }} {{ store.unitLabel() }} c/u
                    </div>
                  </div>

                  <div class="flex items-center space-x-2 shrink-0">
                    <div class="flex items-center border border-gray-300 rounded-lg bg-white overflow-hidden">
                      <button
                        type="button"
                        (click)="decrementPiece(i)"
                        class="w-7 h-7 flex items-center justify-center font-bold text-gray-600 active:bg-gray-200 text-sm"
                      >
                        -
                      </button>
                      <input
                        type="number"
                        min="1"
                        [ngModel]="p.quantity"
                        (ngModelChange)="store.updatePieceQuantity(i, $event)"
                        class="w-10 text-center font-bold text-xs py-1 border-none focus:outline-none"
                      />
                      <button
                        type="button"
                        (click)="incrementPiece(i)"
                        class="w-7 h-7 flex items-center justify-center font-bold text-gray-600 active:bg-gray-200 text-sm"
                      >
                        +
                      </button>
                    </div>

                    <button
                      type="button"
                      (click)="store.removePiece(i)"
                      class="text-rose-600 hover:text-rose-800 p-1 text-sm font-bold"
                      title="Quitar retazo"
                    >
                      ✕
                    </button>
                  </div>
                </div>
              }
            </div>
          }
        </div>

        <!-- 3. Balance Matemático de Medidas -->
        @if (store.pieces().length > 0) {
          <div
            class="p-4 rounded-xl border space-y-2"
            [ngClass]="{
              'bg-emerald-50 border-emerald-300': store.isExact(),
              'bg-amber-50 border-amber-300': store.hasWaste(),
              'bg-rose-50 border-rose-300': store.isExceeded()
            }"
          >
            <div class="flex items-center justify-between text-xs font-bold">
              <span>Balance de Medidas:</span>
              <span class="font-mono">
                {{ store.piecesMeasure() | number:'1.2-4' }} / {{ store.originalMeasure() | number:'1.2-4' }} {{ store.unitLabel() }}
              </span>
            </div>

            <!-- Diagnóstico y Estado -->
            @if (store.isExact()) {
              <div class="text-xs text-emerald-800 font-semibold flex items-center space-x-1">
                <span>✓ Balance exacto: no se genera merma física.</span>
              </div>
            } @else if (store.hasWaste()) {
              <div class="text-xs text-amber-900 font-semibold space-y-1">
                <div>⚠️ Merma resultante: <strong class="font-mono">{{ store.wasteAmount() }} {{ store.unitLabel() }}</strong></div>
                <p class="text-[11px] text-amber-800 font-normal">
                  Debes documentar el motivo y la causa física de la merma a continuación.
                </p>
              </div>
            } @else if (store.isExceeded()) {
              <div class="text-xs text-rose-800 font-bold space-y-1">
                <div>⛔ Exceso de piezas: los retazos superan la medida de la pieza madre.</div>
                <p class="text-[11px] font-normal text-rose-700">
                  Revisa las medidas o cantidades. No es posible generar más volumen del disponible.
                </p>
              </div>
            }
          </div>
        }

        <!-- 4. Documentación de Merma Obligatoria (si hasWaste) -->
        @if (store.hasWaste()) {
          <div class="bg-white rounded-xl border border-amber-300 p-4 shadow-sm space-y-3">
            <h2 class="text-xs font-bold text-amber-900 uppercase tracking-wider">
              Documentación Obligatoria de Merma
            </h2>

            <div class="space-y-3 text-xs">
              <div>
                <label class="block font-semibold text-gray-700 mb-1">Motivo de merma:</label>
                <select
                  [ngModel]="store.wasteReasonCode()"
                  (ngModelChange)="store.setWasteReasonCode($event)"
                  class="w-full p-2 bg-gray-50 border border-gray-300 rounded-lg font-medium"
                >
                  <option value="merma_corte">Merma por Aserrado o Corte</option>
                </select>
              </div>

              <div>
                <label class="block font-semibold text-gray-700 mb-1">
                  Observación de merma (obligatoria):
                </label>
                <textarea
                  rows="2"
                  [ngModel]="store.wasteObservation()"
                  (ngModelChange)="store.setWasteObservation($event)"
                  placeholder="Detalla la razón física del residuo (ej. nudo muerto, despunte con rajadura, aserrín)..."
                  class="w-full p-2 bg-gray-50 border rounded-lg focus:ring-2 focus:ring-amber-500 focus:bg-white focus:outline-none"
                  [class.border-red-400]="!store.wasteObservation().trim()"
                ></textarea>
                @if (!store.wasteObservation().trim()) {
                  <p class="text-[11px] text-red-600 font-medium">La observación es requerida para cortes con merma.</p>
                }
              </div>
            </div>
          </div>
        }
      }

      <!-- Barra de Envío Inferior Mobile-First -->
      <div class="fixed bottom-0 left-0 right-0 p-4 bg-white/95 backdrop-blur-md border-t border-gray-200 shadow-lg z-40">
        <div class="max-w-2xl mx-auto flex items-center justify-between gap-3">
          <div class="text-xs">
            @if (store.isExceeded()) {
              <span class="text-red-600 font-bold block">Medida excedida</span>
            } @else if (store.hasWaste() && !store.wasteObservation().trim()) {
              <span class="text-amber-800 font-medium block">Falta observación de merma</span>
            } @else if (store.canSubmit()) {
              <span class="text-emerald-700 font-bold block">Listo para cortar</span>
            } @else {
              <span class="text-gray-400 block">Completa los datos del corte</span>
            }
          </div>

          <button
            type="button"
            (click)="store.submitCut()"
            [disabled]="!store.canSubmit() || store.isSubmitting()"
            class="px-6 py-3 rounded-xl bg-amber-800 hover:bg-amber-900 disabled:opacity-40 text-white font-bold text-sm shadow-md transition-all active:scale-95"
          >
            @if (store.isSubmitting()) {
              Procesando...
            } @else {
              Confirmar Corte
            }
          </button>
        </div>
      </div>

      <!-- Modal Selector de Pieza Madre -->
      @if (showOriginalPicker()) {
        <app-variant-picker-modal
          (pick)="onOriginalPicked($event)"
          (close)="showOriginalPicker.set(false)"
        ></app-variant-picker-modal>
      }

      <!-- Modal Selector de Retazo Existente -->
      @if (showPiecePicker()) {
        <app-variant-picker-modal
          (pick)="onPiecePicked($event)"
          (close)="showPiecePicker.set(false)"
        ></app-variant-picker-modal>
      }

      <!-- Modal de Creación Rápida de Medida (Precision 3) -->
      @if (showQuickModal()) {
        <app-quick-variant-modal
          [productTypeId]="store.originalVariant()?.product_type_id || 'tablon'"
          [baseAttributes]="store.originalVariant()?.attributes"
          (created)="onQuickVariantCreated($event)"
          (close)="showQuickModal.set(false)"
        ></app-quick-variant-modal>
      }
    </div>
  `
})
export class CutPageComponent {
  readonly store = inject(CutStore);
  readonly authStore = inject(AuthStore);

  readonly showOriginalPicker = signal<boolean>(false);
  readonly showPiecePicker = signal<boolean>(false);
  readonly showQuickModal = signal<boolean>(false);

  onOriginalPicked(v: SelectedVariantPayload): void {
    this.store.selectOriginalVariant(v);
    this.showOriginalPicker.set(false);
  }

  onPiecePicked(v: SelectedVariantPayload): void {
    this.store.addPiece(v, 1);
    this.showPiecePicker.set(false);
  }

  onQuickVariantCreated(v: SelectedVariantPayload): void {
    this.store.addPiece(v, 1);
    this.showQuickModal.set(false);
  }

  getPieceUnitMeasure(v: SelectedVariantPayload): number {
    if (this.store.isTablon()) {
      return calculateTablonPT(v.attributes);
    }
    return calculateTriplayAreaM2(v.attributes);
  }

  incrementPiece(index: number): void {
    const p = this.store.pieces()[index];
    if (p) {
      this.store.updatePieceQuantity(index, p.quantity + 1);
    }
  }

  decrementPiece(index: number): void {
    const p = this.store.pieces()[index];
    if (p && p.quantity > 1) {
      this.store.updatePieceQuantity(index, p.quantity - 1);
    }
  }
}
