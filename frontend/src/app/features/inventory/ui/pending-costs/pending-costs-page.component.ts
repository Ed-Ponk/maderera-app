import { Component, OnInit, effect, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { PendingCostsStore } from '../../state/pending-costs.store';
import { PendingCostItem } from '../../data-access/inventory.models';

@Component({
  selector: 'app-pending-costs-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  providers: [PendingCostsStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Header -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Costos Pendientes de Ingreso</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ store.authStore.activeWarehouse()?.name ?? 'Todas las sedes' }}</span>
            </p>
          </div>
        </div>

        <button
          (click)="store.loadPendingCosts(true)"
          class="p-2 text-gray-400 hover:text-gray-700 rounded-xl hover:bg-gray-100"
          title="Refrescar lista"
        >
          🔄
        </button>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Banner Informativo -->
        <div class="bg-amber-50 border border-amber-200 rounded-2xl p-3.5 text-xs text-amber-900 space-y-1">
          <div class="font-bold">Bandeja de Regularización de Costos</div>
          <p class="text-amber-800">
            Aquí figuran las partidas ingresadas al almacén sin costo unitario. Completa el costo unitario según factura de compra para valorizar el inventario.
          </p>
        </div>

        @if (store.status() === 'loading' && store.items().length === 0) {
          <div class="py-12 text-center text-xs text-gray-500 font-medium animate-pulse">
            Consultando partidas sin costo...
          </div>
        }

        @if (store.errorMessage()) {
          <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
            {{ store.errorMessage() }}
          </div>
        }

        @if (store.status() === 'success' && store.items().length === 0) {
          <div class="bg-white border-2 border-dashed border-emerald-200 rounded-2xl p-8 text-center space-y-2">
            <div class="text-3xl text-emerald-500">✓</div>
            <h2 class="text-sm font-bold text-gray-800">¡Al día! No hay costos pendientes</h2>
            <p class="text-xs text-gray-500">
              Todas las partidas de ingreso registradas cuentan con su costo unitario asignado.
            </p>
          </div>
        }

        <!-- Lista de Partidas Pendientes -->
        <div class="space-y-3">
          @for (item of store.items(); track item.line_id) {
            <div class="bg-white p-4 rounded-2xl border border-gray-200 shadow-sm space-y-3">
              <div class="flex items-start justify-between">
                <div>
                  <div class="text-sm font-bold text-gray-900">{{ item.product_name }}</div>
                  <div class="text-xs font-mono text-gray-500">{{ item.canonical_key }}</div>
                </div>

                <div class="text-right">
                  <div class="text-sm font-black font-mono text-emerald-700">
                    {{ item.quantity }} piezas
                  </div>
                  <div class="text-[10px] text-gray-400">
                    Doc: <span class="font-mono">{{ item.document_id }}</span>
                  </div>
                </div>
              </div>

              <div class="text-xs text-gray-500 flex flex-wrap gap-x-4 gap-y-1 border-t border-gray-100 pt-2">
                @if (item.supplier) {
                  <div>Proveedor: <span class="font-medium text-gray-700">{{ item.supplier }}</span></div>
                }
                @if (item.reference_text) {
                  <div>Guía/Factura: <span class="font-medium text-gray-700">{{ item.reference_text }}</span></div>
                }
                <div>Fecha: <span class="text-gray-600">{{ item.created_at | date:'dd/MM/yyyy HH:mm' }}</span></div>
              </div>

              <!-- Formulario de Completado de Costo -->
              @if (activeLineId() === item.line_id) {
                <div class="p-3 bg-gray-50 rounded-xl border border-gray-200 space-y-2">
                  <label class="block text-xs font-bold text-gray-700">
                    Costo Unitario (S/.) *
                  </label>
                  <div class="flex items-center gap-2">
                    <input
                      type="text"
                      [(ngModel)]="unitCostInput"
                      placeholder="Ej. 12.50"
                      class="flex-1 px-3 py-1.5 text-sm bg-white rounded-lg border border-gray-300 focus:outline-none focus:ring-2 focus:ring-amber-600 font-mono"
                    />
                    <button
                      (click)="submitCost(item.line_id)"
                      [disabled]="!isUnitCostValid() || store.completingLineId() === item.line_id"
                      class="px-3.5 py-1.5 bg-emerald-700 text-white text-xs font-bold rounded-lg hover:bg-emerald-800 disabled:opacity-40"
                    >
                      {{ store.completingLineId() === item.line_id ? 'Guardando...' : 'Asignar' }}
                    </button>
                    <button
                      (click)="cancelCostInput()"
                      class="px-2.5 py-1.5 text-xs text-gray-600 hover:bg-gray-200 rounded-lg"
                    >
                      Cancelar
                    </button>
                  </div>
                  @if (unitCostInput && !isUnitCostValid()) {
                    <p class="text-[11px] text-rose-600 font-medium">
                      Formato inválido. Debe ser un número positivo con hasta 4 decimales (ej. 15.5000).
                    </p>
                  }
                  @if (store.completeError() && store.completingLineId() === null) {
                    <p class="text-[11px] text-rose-600 font-medium">
                      {{ store.completeError() }}
                    </p>
                  }
                </div>
              } @else {
                <div class="flex justify-end pt-1">
                  <button
                    (click)="startCostInput(item.line_id)"
                    class="px-3 py-1.5 bg-amber-700 text-white text-xs font-bold rounded-xl hover:bg-amber-800 shadow-sm"
                  >
                    Asignar Costo
                  </button>
                </div>
              }
            </div>
          }
        </div>

        @if (store.nextCursor()) {
          <div class="pt-4 text-center">
            <button
              (click)="store.loadPendingCosts(false)"
              class="px-4 py-2 bg-white border border-gray-300 text-gray-700 text-xs font-bold rounded-xl hover:bg-gray-50 shadow-sm"
            >
              Cargar más pendientes
            </button>
          </div>
        }
      </main>
    </div>
  `
})
export class PendingCostsPageComponent implements OnInit {
  readonly store = inject(PendingCostsStore);

  readonly activeLineId = signal<string | null>(null);
  unitCostInput = '';

  private readonly unitCostRegex = /^\d{1,10}(\.\d{1,4})?$/;

  constructor() {
    effect(() => {
      const wh = this.store.authStore.activeWarehouse();
      if (wh) {
        this.store.loadPendingCosts(true);
      }
    }, { allowSignalWrites: true });
  }

  ngOnInit(): void {
    this.store.loadPendingCosts(true);
  }

  startCostInput(lineId: string): void {
    this.activeLineId.set(lineId);
    this.unitCostInput = '';
  }

  cancelCostInput(): void {
    this.activeLineId.set(null);
    this.unitCostInput = '';
  }

  isUnitCostValid(): boolean {
    if (!this.unitCostInput) return false;
    const trimmed = this.unitCostInput.trim();
    return this.unitCostRegex.test(trimmed) && parseFloat(trimmed) > 0;
  }

  submitCost(lineId: string): void {
    if (this.isUnitCostValid()) {
      this.store.completeCost(lineId, this.unitCostInput.trim(), () => {
        this.activeLineId.set(null);
        this.unitCostInput = '';
      });
    }
  }
}
