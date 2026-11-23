import { Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { AlertsStore } from '../../../core/state/alerts.store';
import { AuthStore } from '../../../core/state/auth.store';
import { Alert } from '../../../core/models/alerts.models';

@Component({
  selector: 'app-alerts-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Header Mobile-First -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Bandeja de Alertas</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ authStore.activeWarehouse()?.name ?? 'Todas las sedes' }}</span>
            </p>
          </div>
        </div>

        <button
          (click)="refresh()"
          class="p-2 text-gray-400 hover:text-gray-700 rounded-xl hover:bg-gray-100"
          title="Refrescar alertas"
        >
          🔄
        </button>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Filtros Rápidos -->
        <div class="bg-white p-3.5 rounded-2xl border border-gray-200 shadow-sm space-y-3">
          <!-- Filtro de Severidad -->
          <div>
            <label class="block text-[11px] font-bold text-gray-400 uppercase tracking-wider mb-1.5">
              Severidad
            </label>
            <div class="flex flex-wrap gap-1.5">
              <button
                type="button"
                (click)="store.setFilterSeverity('')"
                [class.bg-gray-900]="store.filterSeverity() === ''"
                [class.text-white]="store.filterSeverity() === ''"
                [class.bg-gray-100]="store.filterSeverity() !== ''"
                [class.text-gray-600]="store.filterSeverity() !== ''"
                class="px-2.5 py-1 text-xs font-semibold rounded-lg transition-colors"
              >
                Todas
              </button>
              <button
                type="button"
                (click)="store.setFilterSeverity('critical')"
                [class.bg-rose-600]="store.filterSeverity() === 'critical'"
                [class.text-white]="store.filterSeverity() === 'critical'"
                [class.bg-rose-50]="store.filterSeverity() !== 'critical'"
                [class.text-rose-700]="store.filterSeverity() !== 'critical'"
                class="px-2.5 py-1 text-xs font-semibold rounded-lg transition-colors"
              >
                Crítica
              </button>
              <button
                type="button"
                (click)="store.setFilterSeverity('warning')"
                [class.bg-amber-500]="store.filterSeverity() === 'warning'"
                [class.text-white]="store.filterSeverity() === 'warning'"
                [class.bg-amber-50]="store.filterSeverity() !== 'warning'"
                [class.text-amber-800]="store.filterSeverity() !== 'warning'"
                class="px-2.5 py-1 text-xs font-semibold rounded-lg transition-colors"
              >
                Advertencia
              </button>
              <button
                type="button"
                (click)="store.setFilterSeverity('info')"
                [class.bg-blue-600]="store.filterSeverity() === 'info'"
                [class.text-white]="store.filterSeverity() === 'info'"
                [class.bg-blue-50]="store.filterSeverity() !== 'info'"
                [class.text-blue-700]="store.filterSeverity() !== 'info'"
                class="px-2.5 py-1 text-xs font-semibold rounded-lg transition-colors"
              >
                Info
              </button>
            </div>
          </div>

          <!-- Filtro de Tipo y Estado -->
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 pt-1 border-t border-gray-100">
            <div>
              <label for="filter-type" class="block text-[11px] font-bold text-gray-400 uppercase tracking-wider mb-1">
                Tipo de alerta
              </label>
              <select
                id="filter-type"
                [value]="store.filterAlertType()"
                (change)="onTypeChange($event)"
                class="w-full px-2.5 py-1.5 text-xs bg-gray-50 border border-gray-200 rounded-lg text-gray-700 focus:outline-none focus:ring-1 focus:ring-amber-600"
              >
                <option value="">Todos los tipos</option>
                <option value="stock_minimo">Stock Mínimo</option>
                <option value="stock_negativo">Stock Negativo</option>
                <option value="diferencia_transferencia">Diferencia de Transferencia</option>
                <option value="conciliacion">Conciliación</option>
              </select>
            </div>

            <div class="flex items-center pt-4 sm:pt-5">
              <label class="flex items-center gap-2 cursor-pointer text-xs font-medium text-gray-700">
                <input
                  type="checkbox"
                  [checked]="store.unresolvedOnly()"
                  (change)="onUnresolvedChange($event)"
                  class="rounded text-amber-600 focus:ring-amber-500 h-4 w-4"
                />
                Solo no resueltas
              </label>
            </div>
          </div>
        </div>

        <!-- Estado de Carga y Errores -->
        @if (store.status() === 'loading' && store.alerts().length === 0) {
          <div class="py-12 text-center text-xs text-gray-500 font-medium animate-pulse">
            Consultando alertas del sistema...
          </div>
        }

        @if (store.errorMessage()) {
          <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
            {{ store.errorMessage() }}
          </div>
        }

        <!-- Bandeja Vacía -->
        @if (store.status() === 'success' && store.alerts().length === 0) {
          <div class="bg-white border-2 border-dashed border-emerald-200 rounded-2xl p-8 text-center space-y-2">
            <div class="text-3xl text-emerald-500">✓</div>
            <h2 class="text-sm font-bold text-gray-800">¡Bandeja al día!</h2>
            <p class="text-xs text-gray-500">
              No se registran alertas pendientes con los filtros seleccionados.
            </p>
          </div>
        }

        <!-- Lista de Alertas -->
        <div class="space-y-3">
          @for (alert of store.alerts(); track alert.id) {
            <div class="bg-white p-4 rounded-2xl border border-gray-200 shadow-sm space-y-3">
              <!-- Top Card: Severidad, Tipo y Estado -->
              <div class="flex items-start justify-between gap-2">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span
                    [ngClass]="getSeverityClass(alert.severity)"
                    class="px-2 py-0.5 text-[11px] font-black uppercase rounded-md"
                  >
                    {{ alert.severity }}
                  </span>

                  <span class="px-2 py-0.5 text-[11px] font-bold bg-gray-100 text-gray-700 rounded-md">
                    {{ getTypeName(alert.alert_type) }}
                  </span>
                </div>

                @if (alert.resolved_at) {
                  <span class="px-2 py-0.5 text-[11px] font-bold bg-emerald-50 text-emerald-700 rounded-md flex items-center gap-1">
                    ✓ Resuelta
                  </span>
                } @else {
                  <span class="px-2 py-0.5 text-[11px] font-bold bg-amber-50 text-amber-700 rounded-md flex items-center gap-1">
                    ● Pendiente
                  </span>
                }
              </div>

              <!-- Detalle Human-Readable según Payload -->
              <div class="text-xs text-gray-800 space-y-1">
                @if (alert.alert_type === 'stock_minimo' || alert.alert_type === 'min_stock') {
                  <div class="font-bold text-gray-900">
                    {{ alert.payload['product_name'] ?? alert.payload['canonical_key'] ?? 'Producto en catálogo' }}
                  </div>
                  <div class="text-gray-600 flex flex-wrap gap-x-4">
                    <span>Saldo actual: <strong class="text-amber-800">{{ alert.payload['current_balance'] ?? 0 }}</strong></span>
                    <span>Mínimo requerido: <strong class="text-gray-700">{{ alert.payload['min_stock'] ?? 0 }}</strong></span>
                  </div>
                } @else if (alert.alert_type === 'stock_negativo') {
                  <div class="font-bold text-rose-800">
                    {{ alert.payload['product_name'] ?? alert.payload['canonical_key'] ?? 'Partida en negativo' }}
                  </div>
                  <div class="text-gray-600 flex flex-wrap gap-x-4">
                    <span>Saldo actual: <strong class="text-rose-700">{{ alert.payload['current_balance'] ?? alert.payload['balance'] ?? 0 }}</strong></span>
                    @if (alert.payload['document_id']) {
                      <span>Doc: <span class="font-mono text-gray-500">{{ alert.payload['document_id'] }}</span></span>
                    }
                  </div>
                } @else if (alert.alert_type === 'diferencia_transferencia') {
                  <div class="font-bold text-gray-900">
                    Discrepancia en recepción de transferencia
                  </div>
                  <div class="text-gray-600 space-y-0.5">
                    <div>Motivo: <strong class="text-amber-900">{{ alert.payload['difference_reason'] ?? 'Diferencia' }}</strong></div>
                    <div>Despachado: <strong>{{ alert.payload['quantity_dispatched'] }}</strong> | Recibido: <strong>{{ alert.payload['quantity_received'] }}</strong></div>
                    @if (alert.payload['difference_observation']) {
                      <div class="italic text-gray-500">Obs: {{ alert.payload['difference_observation'] }}</div>
                    }
                  </div>
                } @else {
                  <div class="font-medium text-gray-800">
                    {{ alert.payload['message'] ?? alert.payload['description'] ?? 'Alerta de sistema' }}
                  </div>
                }
              </div>

              <!-- Footer: Fecha y Acción de Resolución -->
              <div class="flex items-center justify-between border-t border-gray-100 pt-2.5 text-[11px] text-gray-500">
                <div>
                  {{ alert.created_at | date:'dd/MM/yyyy HH:mm' }}
                  @if (alert.resolved_at) {
                    <span class="block text-[10px] text-emerald-700">
                      Resuelta: {{ alert.resolved_at | date:'dd/MM/yyyy HH:mm' }}
                    </span>
                  }
                </div>

                @if (!alert.resolved_at) {
                  <button
                    type="button"
                    (click)="resolveAlert(alert.id)"
                    [disabled]="store.resolvingAlertId() === alert.id"
                    class="px-3 py-1 bg-gray-900 text-white font-bold rounded-lg hover:bg-black disabled:opacity-40 shadow-sm"
                  >
                    {{ store.resolvingAlertId() === alert.id ? 'Resolviendo...' : 'Resolver' }}
                  </button>
                }
              </div>
            </div>
          }
        </div>
      </main>
    </div>
  `
})
export class AlertsPageComponent implements OnInit {
  readonly store = inject(AlertsStore);
  readonly authStore = inject(AuthStore);

  ngOnInit(): void {
    this.refresh();
  }

  refresh(): void {
    this.store.loadAlerts();
    this.store.loadUnreadCount();
  }

  onTypeChange(event: Event): void {
    const select = event.target as HTMLSelectElement;
    this.store.setFilterAlertType(select.value);
  }

  onUnresolvedChange(event: Event): void {
    const check = event.target as HTMLInputElement;
    this.store.setUnresolvedOnly(check.checked);
  }

  resolveAlert(alertId: string): void {
    this.store.resolveAlert(alertId);
  }

  getSeverityClass(sev: string): string {
    switch (sev) {
      case 'critical':
        return 'bg-rose-100 text-rose-800 border border-rose-200';
      case 'warning':
        return 'bg-amber-100 text-amber-800 border border-amber-200';
      case 'info':
      default:
        return 'bg-blue-100 text-blue-800 border border-blue-200';
    }
  }

  getTypeName(type: string): string {
    switch (type) {
      case 'stock_minimo':
      case 'min_stock':
        return 'Stock Mínimo';
      case 'stock_negativo':
        return 'Stock Negativo';
      case 'diferencia_transferencia':
        return 'Diferencia Transferencia';
      case 'conciliacion':
        return 'Conciliación';
      default:
        return type;
    }
  }
}
