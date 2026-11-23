import { Component, OnInit, effect, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule } from '@angular/router';
import { StockStore } from '../../state/stock.store';
import { AuthStore } from '../../../../core/state/auth.store';

@Component({
  selector: 'app-stock-page',
  standalone: true,
  imports: [CommonModule, RouterModule],
  providers: [StockStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Header Mobile-First -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 shadow-sm">
        <div class="flex items-center justify-between mb-2">
          <div>
            <h1 class="text-lg font-black tracking-tight text-gray-900">Control de Existencias</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ authStore.activeWarehouse()?.name ?? 'Sin sede' }}</span>
            </p>
          </div>

          <!-- Acciones Rápidas -->
          <div class="flex gap-1.5">
            @if (canOperateEntry()) {
              <a
                routerLink="/inventario/ingresos/nuevo"
                class="px-2.5 py-1.5 bg-emerald-700 text-white text-xs font-bold rounded-xl hover:bg-emerald-800 shadow-sm"
              >
                + Ingreso
              </a>
            }
            @if (canOperateExit()) {
              <a
                routerLink="/inventario/salidas/nueva"
                class="px-2.5 py-1.5 bg-rose-700 text-white text-xs font-bold rounded-xl hover:bg-rose-800 shadow-sm"
              >
                - Salida
              </a>
            }
          </div>
        </div>

        <!-- Barra de Búsqueda -->
        <div class="relative mb-2.5">
          <input
            type="text"
            [value]="stockStore.searchTerm()"
            (input)="onSearchInput($event)"
            placeholder="Buscar por madera, clave, SKU..."
            class="w-full pl-9 pr-8 py-2 text-sm bg-gray-100 rounded-xl border-none focus:ring-2 focus:ring-amber-600 focus:bg-white focus:outline-none"
          />
          <span class="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none text-gray-400">🔍</span>
          @if (stockStore.searchTerm()) {
            <button (click)="stockStore.setSearchTerm('')" class="absolute inset-y-0 right-0 pr-3 flex items-center text-gray-400">✕</button>
          }
        </div>

        <!-- Selector de Modo de Vista (Sede vs Consolidado) y accesos -->
        <div class="flex items-center justify-between text-xs font-bold pt-1">
          <div class="flex gap-1 bg-gray-100 p-0.5 rounded-lg">
            <button
              (click)="stockStore.setViewMode('warehouse')"
              [class.bg-white]="stockStore.viewMode() === 'warehouse'"
              [class.shadow-sm]="stockStore.viewMode() === 'warehouse'"
              [class.text-amber-900]="stockStore.viewMode() === 'warehouse'"
              class="px-3 py-1 rounded-md transition-all text-gray-600"
            >
              Esta Sede
            </button>
            <button
              (click)="stockStore.setViewMode('consolidated')"
              [class.bg-white]="stockStore.viewMode() === 'consolidated'"
              [class.shadow-sm]="stockStore.viewMode() === 'consolidated'"
              [class.text-amber-900]="stockStore.viewMode() === 'consolidated'"
              class="px-3 py-1 rounded-md transition-all text-gray-600"
            >
              Consolidado
            </button>
          </div>

          <div class="flex flex-wrap gap-2">
            @if (canAdjust()) {
              <a routerLink="/inventario/ajustes/nuevo" class="text-amber-800 hover:underline">Ajustar</a>
              <a routerLink="/inventario/cortes/nuevo" class="text-amber-800 hover:underline">Corte</a>
            }
            @if (authStore.canViewCosts()) {
              <a routerLink="/inventario/carga-inicial" class="text-amber-800 hover:underline">Carga Inicial</a>
              <a routerLink="/inventario/aperturas/costos-pendientes" class="text-amber-800 hover:underline">Aperturas</a>
              <a routerLink="/inventario/costos-pendientes" class="text-amber-800 hover:underline">Pendientes</a>
              <a routerLink="/inventario/stock/no-regularizado" class="text-rose-700 hover:underline">Negativos</a>
            }
          </div>
        </div>
      </header>

      <!-- Contenido Principal -->
      <main class="p-4 space-y-3">
        @if (stockStore.status() === 'loading') {
          <div class="py-12 text-center text-sm text-gray-400">Cargando inventario...</div>
        } @else if (stockStore.status() === 'error') {
          <div class="p-4 bg-red-50 border border-red-200 rounded-2xl text-xs text-red-700 text-center">
            {{ stockStore.errorMessage() }}
            <button (click)="reload()" class="block mx-auto mt-2 font-bold underline">Reintentar</button>
          </div>
        } @else if (stockStore.totalItemsCount() === 0) {
          <div class="py-12 text-center text-sm text-gray-400">No se encontraron existencias de stock.</div>
        } @else {
          <!-- Lista por Sede -->
          @if (stockStore.viewMode() === 'warehouse') {
            @for (item of stockStore.filteredWarehouseStock(); track item.variant_id) {
              <div class="bg-white p-3.5 rounded-2xl border border-gray-100 shadow-sm flex items-center justify-between">
                <div>
                  <h3 class="text-sm font-bold text-gray-900">{{ item.product_name ?? item.sku ?? 'Variante' }}</h3>
                  <div class="text-xs text-gray-500 font-mono">{{ item.canonical_key ?? item.variant_id }}</div>
                  <div class="mt-1">
                    @if (item.current_stock < 0) {
                      <span class="inline-block px-2 py-0.5 rounded-full text-[10px] font-black bg-red-100 text-red-800">
                        Stock Negativo ({{ item.current_stock }})
                      </span>
                    } @else if (item.current_stock <= 5) {
                      <span class="inline-block px-2 py-0.5 rounded-full text-[10px] font-black bg-amber-100 text-amber-800">
                        Stock Bajo ({{ item.current_stock }})
                      </span>
                    } @else {
                      <span class="inline-block px-2 py-0.5 rounded-full text-[10px] font-black bg-emerald-100 text-emerald-800">
                        Disponible: {{ item.current_stock }}
                      </span>
                    }
                  </div>
                </div>

                <a
                  [routerLink]="['/inventario/kardex']"
                  [queryParams]="{ variant_id: item.variant_id }"
                  class="px-3 py-1.5 bg-gray-100 text-gray-700 text-xs font-bold rounded-xl hover:bg-gray-200"
                >
                  Kardex
                </a>
              </div>
            }
          } @else {
            <!-- Lista Consolidada -->
            @for (c of stockStore.filteredConsolidatedStock(); track c.variant_id) {
              <div class="bg-white p-3.5 rounded-2xl border border-gray-100 shadow-sm">
                <div class="flex items-center justify-between mb-2">
                  <div>
                    <h3 class="text-sm font-bold text-gray-900">{{ c.product_name ?? 'Variante' }}</h3>
                    <div class="text-xs text-gray-500 font-mono">{{ c.canonical_key ?? c.variant_id }}</div>
                  </div>
                  <span class="text-sm font-black text-amber-900">Total: {{ c.total_stock }}</span>
                </div>

                <div class="space-y-1 pt-2 border-t border-gray-50 text-xs text-gray-600">
                  @for (wb of c.warehouse_balances; track wb.warehouse_id) {
                    <div class="flex justify-between">
                      <span>Sede {{ wb.warehouse_id.substring(0, 8) }}</span>
                      <span class="font-bold" [class.text-red-600]="wb.current_stock < 0">{{ wb.current_stock }}</span>
                    </div>
                  }
                </div>
              </div>
            }
          }
        }
      </main>
    </div>
  `
})
export class StockPageComponent implements OnInit {
  readonly stockStore = inject(StockStore);
  readonly authStore = inject(AuthStore);

  constructor() {
    // Sincronizar automáticamente cuando cambia la sede activa en el header
    effect(() => {
      const wh = this.authStore.activeWarehouse();
      if (wh && this.stockStore.viewMode() === 'warehouse') {
        this.stockStore.loadStockForActiveWarehouse();
      }
    }, { allowSignalWrites: true });
  }

  ngOnInit(): void {
    this.reload();
  }

  reload(): void {
    if (this.stockStore.viewMode() === 'warehouse') {
      this.stockStore.loadStockForActiveWarehouse();
    } else {
      this.stockStore.loadConsolidatedStock();
    }
  }

  onSearchInput(event: Event): void {
    const val = (event.target as HTMLInputElement).value;
    this.stockStore.setSearchTerm(val);
  }

  canOperateEntry(): boolean {
    const r = this.authStore.role();
    return r === 'dueño' || r === 'administrativo' || r === 'encargado_almacen';
  }

  canOperateExit(): boolean {
    const r = this.authStore.role();
    return r === 'dueño' || r === 'administrativo' || r === 'ventas' || r === 'encargado_almacen';
  }

  canAdjust(): boolean {
    const r = this.authStore.role();
    return r === 'dueño' || r === 'administrativo' || r === 'encargado_almacen';
  }
}
