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
    <!-- Page Header -->
    <div class="page-header">
      <div class="page-header-text">
        <h1 class="page-title">Bandeja de Alertas</h1>
        <p class="page-subtitle">
          Sede: <strong>{{ authStore.activeWarehouse()?.name ?? 'Todas las sedes' }}</strong>
        </p>
      </div>
      <button class="btn btn-outline" (click)="refresh()" title="Refrescar alertas">
        🔄 Actualizar
      </button>
    </div>

    <!-- Filters -->
    <div class="filter-bar">
      <!-- Severity Filter -->
      <div class="filter-section">
        <label class="filter-label">Severidad</label>
        <div class="filter-chips">
          <button type="button" class="chip" [class.chip-active]="store.filterSeverity() === ''"
            (click)="store.setFilterSeverity('')">Todas</button>
          <button type="button" class="chip chip-critical" [class.chip-active]="store.filterSeverity() === 'critical'"
            (click)="store.setFilterSeverity('critical')">Crítica</button>
          <button type="button" class="chip chip-warning" [class.chip-active]="store.filterSeverity() === 'warning'"
            (click)="store.setFilterSeverity('warning')">Advertencia</button>
          <button type="button" class="chip chip-info" [class.chip-active]="store.filterSeverity() === 'info'"
            (click)="store.setFilterSeverity('info')">Info</button>
        </div>
      </div>

      <!-- Type & Status Filters -->
      <div class="filter-row">
        <div class="filter-group">
          <label for="filter-type" class="filter-label">Tipo de alerta</label>
          <select id="filter-type" class="form-select" [value]="store.filterAlertType()" (change)="onTypeChange($event)">
            <option value="">Todos los tipos</option>
            <option value="stock_minimo">Stock Mínimo</option>
            <option value="stock_negativo">Stock Negativo</option>
            <option value="diferencia_transferencia">Diferencia de Transferencia</option>
            <option value="conciliacion">Conciliación</option>
          </select>
        </div>
        <div class="filter-group filter-check">
          <label class="checkbox-label">
            <input type="checkbox" [checked]="store.unresolvedOnly()" (change)="onUnresolvedChange($event)" />
            <span>Solo no resueltas</span>
          </label>
        </div>
      </div>
    </div>

    <!-- Loading State -->
    @if (store.status() === 'loading' && store.alerts().length === 0) {
      <div class="state-container">
        <div class="state-spinner"></div>
        <p class="state-text">Consultando alertas del sistema...</p>
      </div>
    }

    <!-- Error -->
    @if (store.errorMessage()) {
      <div class="error-banner">{{ store.errorMessage() }}</div>
    }

    <!-- Empty State -->
    @if (store.status() === 'success' && store.alerts().length === 0) {
      <div class="state-container state-empty">
        <span class="state-icon">✓</span>
        <h3 class="state-title">¡Bandeja al día!</h3>
        <p class="state-text">No se registran alertas pendientes con los filtros seleccionados.</p>
      </div>
    }

    <!-- Alerts List -->
    <div class="alerts-list">
      @for (alert of store.alerts(); track alert.id) {
        <div class="alert-card">
          <div class="alert-top">
            <div class="alert-badges">
              <span class="severity-badge" [ngClass]="getSeverityClass(alert.severity)">
                {{ alert.severity }}
              </span>
              <span class="type-badge">{{ getTypeName(alert.alert_type) }}</span>
            </div>
            @if (alert.resolved_at) {
              <span class="resolve-badge resolve-done">✓ Resuelta</span>
            } @else {
              <span class="resolve-badge resolve-pending">● Pendiente</span>
            }
          </div>

          <!-- Alert Detail -->
          <div class="alert-detail">
            @if (alert.alert_type === 'stock_minimo' || alert.alert_type === 'min_stock') {
              <div class="alert-title">
                {{ alert.payload['product_name'] ?? alert.payload['canonical_key'] ?? 'Producto en catálogo' }}
              </div>
              <div class="alert-meta">
                <span>Saldo actual: <strong class="text-warning">{{ alert.payload['current_balance'] ?? 0 }}</strong></span>
                <span>Mínimo requerido: <strong>{{ alert.payload['min_stock'] ?? 0 }}</strong></span>
              </div>
            } @else if (alert.alert_type === 'stock_negativo') {
              <div class="alert-title text-danger">
                {{ alert.payload['product_name'] ?? alert.payload['canonical_key'] ?? 'Partida en negativo' }}
              </div>
              <div class="alert-meta">
                <span>Saldo actual: <strong class="text-danger">{{ alert.payload['current_balance'] ?? alert.payload['balance'] ?? 0 }}</strong></span>
                @if (alert.payload['document_id']) {
                  <span>Doc: <code>{{ alert.payload['document_id'] }}</code></span>
                }
              </div>
            } @else if (alert.alert_type === 'diferencia_transferencia') {
              <div class="alert-title">Discrepancia en recepción de transferencia</div>
              <div class="alert-meta-stack">
                <div>Motivo: <strong class="text-warning">{{ alert.payload['difference_reason'] ?? 'Diferencia' }}</strong></div>
                <div>Despachado: <strong>{{ alert.payload['quantity_dispatched'] }}</strong> | Recibido: <strong>{{ alert.payload['quantity_received'] }}</strong></div>
                @if (alert.payload['difference_observation']) {
                  <div class="text-muted" style="font-style: italic;">Obs: {{ alert.payload['difference_observation'] }}</div>
                }
              </div>
            } @else {
              <div class="alert-title">
                {{ alert.payload['message'] ?? alert.payload['description'] ?? 'Alerta de sistema' }}
              </div>
            }
          </div>

          <!-- Footer -->
          <div class="alert-footer">
            <div class="alert-date">
              {{ alert.created_at | date:'dd/MM/yyyy HH:mm' }}
              @if (alert.resolved_at) {
                <span class="resolve-date">Resuelta: {{ alert.resolved_at | date:'dd/MM/yyyy HH:mm' }}</span>
              }
            </div>
            @if (!alert.resolved_at) {
              <button type="button" class="btn-resolve" (click)="resolveAlert(alert.id)"
                [disabled]="store.resolvingAlertId() === alert.id">
                {{ store.resolvingAlertId() === alert.id ? 'Resolviendo...' : 'Resolver' }}
              </button>
            }
          </div>
        </div>
      }
    </div>
  `,
  styles: [`
    .page-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: flex-start;
      gap: var(--space-3);
      margin-bottom: var(--space-5);
    }
    .page-title { font-size: var(--font-xl); font-weight: 700; color: var(--text-primary); margin: 0; }
    .page-subtitle { font-size: var(--font-base); color: var(--text-tertiary); margin: var(--space-1) 0 0 0; }
    .page-subtitle strong { color: var(--text-primary); }

    .btn { display: inline-flex; align-items: center; gap: var(--space-2); height: 40px; padding: 0 var(--space-4); border-radius: var(--radius-lg); font-weight: 600; font-size: var(--font-base); cursor: pointer; transition: all var(--transition-fast); border: none; }
    .btn-outline { background: var(--surface-card); color: var(--text-secondary); border: 1px solid var(--border-medium); }
    .btn-outline:hover { background: var(--gray-50); }

    .filter-bar {
      background: var(--surface-card); border: 1px solid var(--border-light); border-radius: var(--radius-xl);
      padding: var(--space-4); margin-bottom: var(--space-5); box-shadow: var(--shadow-xs);
      display: flex; flex-direction: column; gap: var(--space-3);
    }
    .filter-section { display: flex; flex-direction: column; gap: var(--space-2); }
    .filter-label { font-size: var(--font-xs); font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; color: var(--text-muted); }
    .filter-chips { display: flex; flex-wrap: wrap; gap: var(--space-2); }
    .chip {
      padding: 4px 12px; border-radius: var(--radius-md); font-size: var(--font-sm); font-weight: 600;
      background: var(--gray-100); color: var(--text-secondary); border: 1px solid transparent; cursor: pointer; transition: all var(--transition-fast);
    }
    .chip:hover { background: var(--gray-200); }
    .chip.chip-active { background: var(--gray-800); color: var(--white); }
    .chip-critical.chip-active { background: var(--danger-600); color: var(--white); }
    .chip-warning.chip-active { background: var(--warning-600); color: var(--white); }
    .chip-info.chip-active { background: var(--primary-500); color: var(--white); }

    .filter-row { display: flex; flex-direction: column; gap: var(--space-3); padding-top: var(--space-3); border-top: 1px solid var(--border-light); }
    .filter-group { display: flex; flex-direction: column; gap: var(--space-1); }
    .filter-check { justify-content: center; }
    .form-select {
      height: 38px; padding: 0 var(--space-3); border: 1px solid var(--border-light); border-radius: var(--radius-md);
      font-size: var(--font-sm); color: var(--text-primary); background: var(--gray-50); outline: none;
    }
    .form-select:focus { border-color: var(--primary-500); }
    .checkbox-label { display: flex; align-items: center; gap: var(--space-2); font-size: var(--font-sm); font-weight: 500; color: var(--text-secondary); cursor: pointer; }

    .state-container { display: flex; flex-direction: column; align-items: center; padding: 3rem var(--space-4); text-align: center; gap: var(--space-3); }
    .state-spinner { width: 32px; height: 32px; border: 3px solid var(--gray-200); border-top-color: var(--primary-500); border-radius: 50%; animation: spin 0.8s linear infinite; }
    .state-icon { font-size: 2rem; }
    .state-title { font-size: var(--font-lg); font-weight: 600; color: var(--text-primary); margin: 0; }
    .state-text { font-size: var(--font-base); color: var(--text-tertiary); margin: 0; }
    .state-empty { background: var(--surface-card); border: 2px dashed var(--border-light); border-radius: var(--radius-xl); }
    .state-empty .state-icon { color: var(--success-500); }

    .error-banner { background: var(--danger-50); border: 1px solid var(--danger-100); color: var(--danger-700); padding: var(--space-3) var(--space-4); border-radius: var(--radius-lg); font-size: var(--font-sm); font-weight: 500; margin-bottom: var(--space-4); }

    .alerts-list { display: flex; flex-direction: column; gap: var(--space-3); }
    .alert-card {
      background: var(--surface-card); border: 1px solid var(--border-light); border-radius: var(--radius-xl);
      padding: var(--space-4); box-shadow: var(--shadow-xs); display: flex; flex-direction: column; gap: var(--space-3);
    }
    .alert-top { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--space-2); flex-wrap: wrap; }
    .alert-badges { display: flex; flex-wrap: wrap; gap: var(--space-1); }
    .severity-badge {
      padding: 2px 8px; font-size: 0.6875rem; font-weight: 700; text-transform: uppercase; border-radius: var(--radius-sm); border: 1px solid;
    }
    .sev-critical { background: var(--danger-50); color: var(--danger-700); border-color: var(--danger-100); }
    .sev-warning { background: var(--warning-50); color: var(--warning-700); border-color: var(--warning-100); }
    .sev-info { background: var(--primary-50); color: var(--primary-600); border-color: var(--primary-100); }
    .type-badge { padding: 2px 8px; font-size: 0.6875rem; font-weight: 600; background: var(--gray-100); color: var(--text-secondary); border-radius: var(--radius-sm); }
    .resolve-badge { padding: 2px 8px; font-size: 0.6875rem; font-weight: 700; border-radius: var(--radius-sm); display: inline-flex; align-items: center; gap: 3px; }
    .resolve-done { background: var(--success-50); color: var(--success-700); }
    .resolve-pending { background: var(--warning-50); color: var(--warning-700); }

    .alert-detail { font-size: var(--font-sm); }
    .alert-title { font-weight: 700; color: var(--text-primary); margin-bottom: var(--space-1); }
    .alert-meta { display: flex; flex-wrap: wrap; gap: var(--space-4); color: var(--text-tertiary); }
    .alert-meta-stack { display: flex; flex-direction: column; gap: 2px; color: var(--text-tertiary); }
    .text-warning { color: var(--warning-700); }
    .text-danger { color: var(--danger-600); }
    .text-muted { color: var(--text-muted); }

    .alert-footer {
      display: flex; justify-content: space-between; align-items: center;
      border-top: 1px solid var(--gray-100); padding-top: var(--space-3);
    }
    .alert-date { font-size: var(--font-xs); color: var(--text-muted); }
    .resolve-date { display: block; font-size: 0.6875rem; color: var(--success-600); }
    .btn-resolve {
      padding: 4px 14px; font-size: var(--font-sm); font-weight: 600;
      background: var(--gray-800); color: var(--white); border: none; border-radius: var(--radius-md); cursor: pointer;
      transition: all var(--transition-fast);
    }
    .btn-resolve:hover:not(:disabled) { background: var(--gray-900); }
    .btn-resolve:disabled { opacity: 0.4; cursor: not-allowed; }

    @media (min-width: 768px) {
      .page-title { font-size: var(--font-2xl); }
      .filter-row { flex-direction: row; align-items: flex-end; }
      .filter-group { flex: 1; }
    }
  `]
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
      case 'critical': return 'sev-critical';
      case 'warning': return 'sev-warning';
      case 'info':
      default: return 'sev-info';
    }
  }

  getTypeName(type: string): string {
    switch (type) {
      case 'stock_minimo':
      case 'min_stock': return 'Stock Mínimo';
      case 'stock_negativo': return 'Stock Negativo';
      case 'diferencia_transferencia': return 'Diferencia Transferencia';
      case 'conciliacion': return 'Conciliación';
      default: return type;
    }
  }
}
