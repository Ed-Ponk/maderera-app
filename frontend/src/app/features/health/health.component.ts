import { Component, inject, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HealthService } from '../../core/http/health.service';
import { AuthStore } from '../../core/state/auth.store';

@Component({
  selector: 'app-health',
  standalone: true,
  imports: [CommonModule],
  template: `
    <!-- Page Header -->
    <div class="page-header">
      <div>
        <h1 class="page-title">Estado del Sistema</h1>
        <p class="page-subtitle">Monitor de conectividad de los servicios centrales.</p>
      </div>
      <span class="overall-badge" [class.badge-ok]="healthService.health()?.status === 'ok'"
                                   [class.badge-error]="healthService.health()?.status !== 'ok'">
        {{ healthService.health()?.status === 'ok' ? '● Operativo' : '● Atención Requerida' }}
      </span>
    </div>

    <div class="health-grid">
      <!-- Main Status Card -->
      <div class="card">
        <h2 class="card-title">Servicios del Sistema</h2>

        <div class="services-list">
          <!-- API -->
          <div class="service-row">
            <div class="service-info">
              <span class="service-icon" aria-hidden="true">⚡</span>
              <div>
                <strong class="service-name">Servicio API</strong>
                <span class="service-desc">Backend Go Monolito Modular</span>
              </div>
            </div>
            <span class="status-tag" [class.tag-ok]="healthService.health()?.status === 'ok'"
                                     [class.tag-error]="healthService.health()?.status !== 'ok'">
              {{ healthService.health()?.status === 'ok' ? 'OK' : 'ERROR' }}
            </span>
          </div>

          <!-- Database -->
          <div class="service-row">
            <div class="service-info">
              <span class="service-icon" aria-hidden="true">🗄️</span>
              <div>
                <strong class="service-name">Base de Datos</strong>
                <span class="service-desc">PostgreSQL 16 (btree_gist)</span>
              </div>
            </div>
            <span class="status-tag" [class.tag-ok]="healthService.health()?.database === 'ok'"
                                     [class.tag-error]="healthService.health()?.database !== 'ok'">
              {{ healthService.health()?.database === 'ok' ? 'Conectado' : 'Desconectado' }}
            </span>
          </div>
        </div>

        <!-- Connection Metadata -->
        <div class="meta-row">
          <div class="meta-item">
            <span class="meta-label">Latencia Red</span>
            <span class="meta-value">{{ healthService.health()?.latencyMs ?? 0 }} ms</span>
          </div>
          <div class="meta-item">
            <span class="meta-label">Última comprobación</span>
            <span class="meta-value">
              {{ healthService.health()?.checkedAt ? (healthService.health()?.checkedAt | date:'HH:mm:ss') : 'Pendiente' }}
            </span>
          </div>
        </div>
      </div>

      <!-- Detailed Metrics (Restricted) -->
      @if (store.canViewHealthDetails()) {
        <div class="card">
          <h2 class="card-title">Métricas Internas</h2>
          <span class="card-label">Uso Administrativo</span>

          @if (healthService.details(); as d) {
            <div class="metrics-grid">
              <div class="metric-card">
                <span class="metric-label">Latencia Interna BD</span>
                <span class="metric-value">{{ d.database.latency_ms.toFixed(2) }} ms</span>
              </div>
              <div class="metric-card">
                <span class="metric-label">Tiempo Activo (Uptime)</span>
                <span class="metric-value">{{ formatUptime(d.uptime_seconds) }}</span>
              </div>
              <div class="metric-card">
                <span class="metric-label">Estado de Conexión</span>
                <span class="metric-value metric-success">{{ d.database.status }}</span>
              </div>
            </div>
          } @else {
            <div class="loading-inline">
              <span class="spinner-sm"></span>
              <span>Obteniendo métricas del servidor...</span>
            </div>
          }
        </div>
      }
    </div>

    <!-- Error Banner -->
    @if (healthService.error()) {
      <div class="error-banner">
        <span aria-hidden="true">⚠️</span>
        {{ healthService.error() }}
      </div>
    }

    <!-- Refresh Button -->
    <button class="btn-refresh"
            (click)="refreshHealth()"
            [disabled]="healthService.loading()">
      @if (healthService.loading()) {
        <span class="spinner-btn"></span>
        <span>Comprobando conexión...</span>
      } @else {
        <span>🔄 Actualizar Estado</span>
      }
    </button>
  `,
  styles: [`
    /* ---- Page Header ---- */
    .page-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: flex-start;
      gap: var(--space-3);
      margin-bottom: var(--space-5);
    }
    .page-title {
      font-size: var(--font-xl);
      font-weight: 700;
      color: var(--text-primary);
      margin: 0;
    }
    .page-subtitle {
      font-size: var(--font-base);
      color: var(--text-tertiary);
      margin: var(--space-1) 0 0 0;
    }
    .overall-badge {
      font-size: var(--font-sm);
      font-weight: 700;
      padding: 4px 12px;
      border-radius: var(--radius-full);
    }
    .badge-ok { background: var(--success-100); color: var(--success-700); }
    .badge-error { background: var(--danger-100); color: var(--danger-700); }

    /* ---- Grid ---- */
    .health-grid {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      margin-bottom: var(--space-5);
    }

    /* ---- Cards ---- */
    .card {
      background: var(--surface-card);
      border: 1px solid var(--border-light);
      border-radius: var(--radius-xl);
      padding: var(--space-5);
      box-shadow: var(--shadow-xs);
    }
    .card-title {
      font-size: var(--font-md);
      font-weight: 700;
      color: var(--text-primary);
      margin: 0 0 var(--space-1) 0;
    }
    .card-label {
      display: block;
      font-size: var(--font-xs);
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--text-muted);
      margin-bottom: var(--space-4);
    }

    /* ---- Services ---- */
    .services-list {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      margin: var(--space-4) 0;
    }
    .service-row {
      display: flex;
      justify-content: space-between;
      align-items: center;
      padding: var(--space-3) var(--space-4);
      background: var(--gray-50);
      border: 1px solid var(--border-light);
      border-radius: var(--radius-lg);
    }
    .service-info {
      display: flex;
      align-items: center;
      gap: var(--space-3);
    }
    .service-icon { font-size: 1.25rem; }
    .service-name {
      display: block;
      font-size: var(--font-base);
      color: var(--text-primary);
      font-weight: 600;
    }
    .service-desc {
      display: block;
      font-size: var(--font-xs);
      color: var(--text-tertiary);
    }
    .status-tag {
      font-size: var(--font-xs);
      font-weight: 700;
      padding: 3px 10px;
      border-radius: var(--radius-sm);
    }
    .tag-ok { background: var(--success-100); color: var(--success-700); }
    .tag-error { background: var(--danger-100); color: var(--danger-700); }

    /* ---- Meta row ---- */
    .meta-row {
      display: flex;
      justify-content: space-between;
      border-top: 1px solid var(--border-light);
      padding-top: var(--space-3);
      gap: var(--space-4);
    }
    .meta-item {
      display: flex;
      flex-direction: column;
      gap: 2px;
    }
    .meta-label {
      font-size: var(--font-xs);
      color: var(--text-tertiary);
    }
    .meta-value {
      font-size: var(--font-base);
      font-weight: 600;
      color: var(--text-primary);
    }

    /* ---- Metrics Grid ---- */
    .metrics-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: var(--space-3);
    }
    .metric-card {
      background: var(--gray-50);
      padding: var(--space-3);
      border-radius: var(--radius-lg);
      border: 1px solid var(--border-light);
    }
    .metric-label {
      display: block;
      font-size: var(--font-xs);
      color: var(--text-tertiary);
      margin-bottom: 2px;
    }
    .metric-value {
      font-size: var(--font-md);
      font-weight: 700;
      color: var(--text-primary);
    }
    .metric-success { color: var(--success-600); text-transform: uppercase; }

    /* ---- Loading inline ---- */
    .loading-inline {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      font-size: var(--font-sm);
      color: var(--text-tertiary);
    }
    .spinner-sm {
      width: 16px;
      height: 16px;
      border: 2px solid var(--gray-300);
      border-top-color: var(--primary-500);
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }

    /* ---- Error Banner ---- */
    .error-banner {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      background: var(--danger-50);
      border: 1px solid var(--danger-100);
      color: var(--danger-700);
      padding: var(--space-3) var(--space-4);
      border-radius: var(--radius-lg);
      font-size: var(--font-sm);
      margin-bottom: var(--space-4);
    }

    /* ---- Refresh button ---- */
    .btn-refresh {
      width: 100%;
      max-width: 400px;
      height: 48px;
      display: flex;
      align-items: center;
      justify-content: center;
      gap: var(--space-2);
      background: var(--primary-500);
      color: var(--white);
      border: none;
      border-radius: var(--radius-lg);
      font-size: var(--font-md);
      font-weight: 600;
      cursor: pointer;
      transition: all var(--transition-fast);
    }
    .btn-refresh:hover:not(:disabled) { background: #1d4ed8; }
    .btn-refresh:disabled { background: var(--gray-400); cursor: not-allowed; }
    .spinner-btn {
      width: 18px;
      height: 18px;
      border: 2px solid rgba(255, 255, 255, 0.3);
      border-top-color: var(--white);
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }

    /* ---- Responsive ---- */
    @media (min-width: 768px) {
      .page-title { font-size: var(--font-2xl); }
      .health-grid {
        flex-direction: row;
      }
      .health-grid .card { flex: 1; }
      .metrics-grid {
        grid-template-columns: 1fr 1fr 1fr;
      }
    }
  `]
})
export class HealthComponent implements OnInit {
  readonly healthService = inject(HealthService);
  readonly store = inject(AuthStore);

  ngOnInit(): void {
    this.refreshHealth();
  }

  refreshHealth(): void {
    this.healthService.checkHealth().subscribe();
    if (this.store.canViewHealthDetails()) {
      this.healthService.checkHealthDetails().subscribe();
    }
  }

  formatUptime(sec: number): string {
    const mins = Math.floor(sec / 60);
    const hours = Math.floor(mins / 60);
    if (hours > 0) return `${hours}h ${mins % 60}m`;
    if (mins > 0) return `${mins}m ${sec % 60}s`;
    return `${sec}s`;
  }
}
