import { Component, OnInit, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { OpeningPendingCostsStore } from '../../state/opening-pending-costs.store';

@Component({
  selector: 'app-opening-pending-costs-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  providers: [OpeningPendingCostsStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Header Mobile-First -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Aperturas sin Costo</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ store.authStore.activeWarehouse()?.name ?? 'Todas las sedes' }}</span>
            </p>
          </div>
        </div>

        <button
          (click)="store.loadOpeningPendingCosts(true)"
          class="p-2 text-gray-400 hover:text-gray-700 rounded-xl hover:bg-gray-100"
          title="Refrescar lista"
        >
          🔄
        </button>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Banner Distintivo: Apertura vs Compras Corrientes -->
        <div class="bg-amber-50 border border-amber-200 rounded-2xl p-3.5 text-xs text-amber-900 space-y-2">
          <div class="flex items-center justify-between">
            <span class="font-bold flex items-center gap-1.5">
              <span>🪵</span> Saldos Iniciales de Apertura
            </span>
            <a
              routerLink="/inventario/costos-pendientes"
              class="text-[11px] font-semibold text-amber-800 underline hover:text-amber-950"
            >
              Ver ingresos corrientes →
            </a>
          </div>
          <p class="text-amber-800 text-[11px] leading-relaxed">
            Esta bandeja contiene exclusivamente partidas creadas mediante <strong>importación de apertura</strong> que no incluyeron costo unitario en la plantilla. Asigna el costo unitario de apertura para establecer la valorización contable inicial.
          </p>
        </div>

        @if (store.status() === 'loading' && store.items().length === 0) {
          <div class="py-12 text-center text-xs text-gray-500 font-medium animate-pulse">
            Consultando partidas de apertura sin costo...
          </div>
        }

        @if (store.errorMessage()) {
          <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
            {{ store.errorMessage() }}
          </div>
        }

        @if (store.completeError()) {
          <div class="p-3 bg-amber-50 border border-amber-200 rounded-xl text-xs text-amber-800 font-medium">
            {{ store.completeError() }}
          </div>
        }

        @if (store.status() === 'success' && store.items().length === 0) {
          <div class="bg-white border-2 border-dashed border-emerald-200 rounded-2xl p-8 text-center space-y-2">
            <div class="text-3xl text-emerald-500">✓</div>
            <h2 class="text-sm font-bold text-gray-800">¡Apertura 100% Valorizada!</h2>
            <p class="text-xs text-gray-500">
              No existen partidas de apertura sin costo unitario asignado en esta sede.
            </p>
          </div>
        }

        <!-- Lista de Partidas de Apertura Pendientes -->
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
                <div>Origen: <span class="font-bold text-amber-900">Apertura Inicial</span></div>
                <div>Fecha: <span class="text-gray-600">{{ item.created_at | date:'dd/MM/yyyy HH:mm' }}</span></div>
              </div>

              <!-- Formulario de Completado de Costo -->
              @if (activeLineId() === item.line_id) {
                <div class="p-3 bg-gray-50 rounded-xl border border-gray-200 space-y-2">
                  <label class="block text-xs font-bold text-gray-700">
                    Costo Unitario de Apertura (S/.) *
                  </label>
                  <div class="flex items-center gap-2">
                    <input
                      type="text"
                      [(ngModel)]="unitCostInput"
                      placeholder="Ej. 18.50"
                      class="flex-1 px-3 py-1.5 text-sm bg-white rounded-lg border border-gray-300 focus:outline-none focus:ring-2 focus:ring-amber-600 font-mono"
                    />
                    <button
                      type="button"
                      (click)="submitCost(item.line_id)"
                      [disabled]="!isUnitCostValid() || store.completingLineId() === item.line_id"
                      class="px-3.5 py-1.5 bg-emerald-700 text-white text-xs font-bold rounded-lg hover:bg-emerald-800 disabled:opacity-40"
                    >
                      {{ store.completingLineId() === item.line_id ? 'Guardando...' : 'Asignar' }}
                    </button>
                    <button
                      type="button"
                      (click)="cancelCostInput()"
                      class="px-2.5 py-1.5 text-xs text-gray-600 hover:bg-gray-200 rounded-lg"
                    >
                      ✕
                    </button>
                  </div>
                </div>
              } @else {
                <div class="border-t border-gray-100 pt-2 flex justify-end">
                  <button
                    type="button"
                    (click)="openCostInput(item.line_id)"
                    class="px-3 py-1.5 bg-amber-50 text-amber-900 border border-amber-200 text-xs font-bold rounded-xl hover:bg-amber-100"
                  >
                    + Asignar Costo Inicial
                  </button>
                </div>
              }
            </div>
          }
        </div>
      </main>
    </div>
  `
})
export class OpeningPendingCostsPageComponent implements OnInit {
  readonly store = inject(OpeningPendingCostsStore);

  readonly activeLineId = signal<string | null>(null);
  unitCostInput = '';

  ngOnInit(): void {
    this.store.loadOpeningPendingCosts(true);
  }

  openCostInput(lineId: string): void {
    this.activeLineId.set(lineId);
    this.unitCostInput = '';
  }

  cancelCostInput(): void {
    this.activeLineId.set(null);
    this.unitCostInput = '';
  }

  isUnitCostValid(): boolean {
    const val = parseFloat(this.unitCostInput);
    return !isNaN(val) && val > 0;
  }

  submitCost(lineId: string): void {
    if (!this.isUnitCostValid()) return;
    this.store.completeCost(lineId, this.unitCostInput, () => {
      this.cancelCostInput();
    });
  }
}
