import { Component, OnInit, effect, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule } from '@angular/router';
import { UnregularizedStockStore } from '../../state/unregularized-stock.store';

@Component({
  selector: 'app-unregularized-page',
  standalone: true,
  imports: [CommonModule, RouterModule],
  providers: [UnregularizedStockStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Header -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Stock No Regularizado</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ store.authStore.activeWarehouse()?.name ?? 'Todas las sedes' }}</span>
            </p>
          </div>
        </div>

        <button
          (click)="store.loadUnregularized()"
          class="p-2 text-gray-400 hover:text-gray-700 rounded-xl hover:bg-gray-100"
          title="Refrescar lista"
        >
          🔄
        </button>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Alerta de Saldos Negativos -->
        <div class="bg-rose-50 border border-rose-200 rounded-2xl p-3.5 text-xs text-rose-900 space-y-1">
          <div class="font-bold flex items-center gap-1.5">
            <span>⚠️</span> Saldos en Negativo que Requieren Acción
          </div>
          <p class="text-rose-800">
            Estas maderas fueron despachadas bajo la política excepcional de salida sin stock. Requieren el registro del ingreso de la madera física o un ajuste documentado para regularizar el inventario.
          </p>
        </div>

        @if (store.status() === 'loading' && store.items().length === 0) {
          <div class="py-12 text-center text-xs text-gray-500 font-medium animate-pulse">
            Buscando saldos negativos...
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
            <h2 class="text-sm font-bold text-gray-800">¡Almacén Regularizado!</h2>
            <p class="text-xs text-gray-500">
              No se detectaron partidas con saldo negativo en esta sede.
            </p>
          </div>
        }

        <!-- Lista de Partidas Negativas -->
        <div class="space-y-3">
          @for (item of store.items(); track item.variant_id) {
            <div class="bg-white p-4 rounded-2xl border border-rose-200 shadow-sm space-y-3">
              <div class="flex items-start justify-between">
                <div>
                  <div class="text-sm font-bold text-gray-900">{{ item.product_name }}</div>
                  <div class="text-xs font-mono text-gray-500">{{ item.canonical_key }}</div>
                </div>

                <div class="text-right">
                  <div class="text-base font-black font-mono text-rose-700 bg-rose-50 px-2 py-0.5 rounded-lg border border-rose-100">
                    {{ item.current_stock }} piezas
                  </div>
                  <div class="text-[10px] text-gray-400 mt-0.5">
                    {{ item.warehouse_name }}
                  </div>
                </div>
              </div>

              @if (item.last_observations) {
                <div class="text-xs text-gray-600 bg-gray-50 p-2.5 rounded-xl border border-gray-100">
                  <span class="font-bold text-gray-700">Última observación:</span> {{ item.last_observations }}
                </div>
              }

              <!-- Acciones de Regularización -->
              <div class="flex items-center justify-between pt-2 border-t border-gray-100 gap-2">
                <a
                  [routerLink]="['/inventario/kardex']"
                  [queryParams]="{ variant_id: item.variant_id, name: item.product_name, key: item.canonical_key }"
                  class="text-xs font-bold text-gray-600 hover:text-gray-900 px-2.5 py-1.5 rounded-lg hover:bg-gray-100"
                >
                  Ver Kardex
                </a>

                <div class="flex gap-1.5">
                  <a
                    routerLink="/inventario/ajustes/nuevo"
                    class="px-2.5 py-1.5 bg-amber-700 text-white text-xs font-bold rounded-xl hover:bg-amber-800 shadow-sm"
                  >
                    Ajustar
                  </a>
                  <a
                    routerLink="/inventario/ingresos/nuevo"
                    class="px-2.5 py-1.5 bg-emerald-700 text-white text-xs font-bold rounded-xl hover:bg-emerald-800 shadow-sm"
                  >
                    + Ingreso
                  </a>
                </div>
              </div>
            </div>
          }
        </div>
      </main>
    </div>
  `
})
export class UnregularizedPageComponent implements OnInit {
  readonly store = inject(UnregularizedStockStore);

  constructor() {
    effect(() => {
      const wh = this.store.authStore.activeWarehouse();
      if (wh) {
        this.store.loadUnregularized();
      }
    }, { allowSignalWrites: true });
  }

  ngOnInit(): void {
    this.store.loadUnregularized();
  }
}
