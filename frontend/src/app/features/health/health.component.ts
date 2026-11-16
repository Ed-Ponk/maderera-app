import { Component, inject, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HealthService } from '../../core/http/health.service';
import { AuthStore } from '../../core/state/auth.store';

@Component({
  selector: 'app-health',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div class="health-screen">
      <div class="card main-card">
        <div class="card-header">
          <h2>Estado del Sistema</h2>
          <span class="badge" [class.badge-ok]="healthService.health()?.status === 'ok'"
                             [class.badge-error]="healthService.health()?.status !== 'ok'">
            {{ healthService.health()?.status === 'ok' ? 'Operativo' : 'Atención Requerida' }}
          </span>
        </div>
        <p class="description">
          Monitor de conectividad de los servicios centrales de la Maderera San Judas Tadeo.
        </p>

        <div class="services-list">
          <!-- Componente 1: Servicio API -->
          <div class="service-item">
            <div class="service-info">
              <span class="service-icon">⚡</span>
              <div>
                <strong>Servicio API</strong>
                <span class="service-type">Backend Go Monolito Modular</span>
              </div>
            </div>
            <div class="service-status">
              @if (healthService.health()?.status === 'ok') {
                <span class="status-tag tag-ok">OK</span>
              } @else {
                <span class="status-tag tag-error">ERROR</span>
              }
            </div>
          </div>

          <!-- Componente 2: Base de Datos -->
          <div class="service-item">
            <div class="service-info">
              <span class="service-icon">🗄️</span>
              <div>
                <strong>Base de Datos</strong>
                <span class="service-type">PostgreSQL 16 (btree_gist)</span>
              </div>
            </div>
            <div class="service-status">
              @if (healthService.health()?.database === 'ok') {
                <span class="status-tag tag-ok">Conectado</span>
              } @else {
                <span class="status-tag tag-error">Desconectado</span>
              }
            </div>
          </div>
        </div>

        <!-- Metadatos de conexión -->
        <div class="meta-section">
          <div class="meta-item">
            <span class="meta-label">Latencia Red:</span>
            <span class="meta-value">{{ healthService.health()?.latencyMs ?? 0 }} ms</span>
          </div>
          <div class="meta-item">
            <span class="meta-label">Comprobación:</span>
            <span class="meta-value">
              {{ healthService.health()?.checkedAt ? (healthService.health()?.checkedAt | date:'HH:mm:ss') : 'Pendiente' }}
            </span>
          </div>
        </div>

        <!-- Métricas Detalladas: Solo Dueño y Administrativo (Requisito 9) -->
        @if (store.canViewHealthDetails()) {
          <div class="details-section">
            <h3 class="details-title">Métricas Internas (Uso Administrativo)</h3>
            @if (healthService.details(); as d) {
              <div class="details-grid">
                <div class="detail-card">
                  <span class="detail-label">Latencia Interna BD</span>
                  <span class="detail-value">{{ d.database.latency_ms.toFixed(2) }} ms</span>
                </div>
                <div class="detail-card">
                  <span class="detail-label">Tiempo Activo (Uptime)</span>
                  <span class="detail-value">{{ formatUptime(d.uptime_seconds) }}</span>
                </div>
                <div class="detail-card">
                  <span class="detail-label">Estado de Conexión</span>
                  <span class="detail-value text-success">{{ d.database.status }}</span>
                </div>
              </div>
            } @else {
              <div class="details-loading">
                <span class="spinner-small"></span> Obteniendo métricas del servidor...
              </div>
            }
          </div>
        }

        @if (healthService.error()) {
          <div class="error-banner">
            {{ healthService.error() }}
          </div>
        }

        <button class="btn-refresh" 
                (click)="refreshHealth()" 
                [disabled]="healthService.loading()">
          @if (healthService.loading()) {
            <span>Comprobando conexión...</span>
          } @else {
            <span>🔄 Actualizar Estado</span>
          }
        </button>
      </div>
    </div>
  `,
  styles: [`
    .health-screen {
      padding: 1rem;
      max-width: 480px;
      margin: 0 auto;
    }
    .card {
      background: #ffffff;
      border-radius: 12px;
      padding: 1.25rem;
      box-shadow: 0 1px 3px rgba(0,0,0,0.1), 0 1px 2px rgba(0,0,0,0.06);
      border: 1px solid #e2e8f0;
    }
    .card-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      margin-bottom: 0.5rem;
    }
    .card-header h2 {
      font-size: 1.15rem;
      font-weight: 700;
      color: #0f172a;
      margin: 0;
    }
    .description {
      font-size: 0.85rem;
      color: #64748b;
      margin-bottom: 1.25rem;
    }
    .badge {
      font-size: 0.75rem;
      font-weight: 700;
      padding: 0.25rem 0.6rem;
      border-radius: 9999px;
    }
    .badge-ok { background: #dcfce7; color: #15803d; }
    .badge-error { background: #fee2e2; color: #b91c1c; }
    .services-list {
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
      margin-bottom: 1.25rem;
    }
    .service-item {
      display: flex;
      justify-content: space-between;
      align-items: center;
      padding: 0.75rem 1rem;
      background: #f8fafc;
      border: 1px solid #e2e8f0;
      border-radius: 8px;
    }
    .service-info {
      display: flex;
      align-items: center;
      gap: 0.75rem;
    }
    .service-icon { font-size: 1.25rem; }
    .service-info strong {
      display: block;
      font-size: 0.9rem;
      color: #1e293b;
    }
    .service-type { font-size: 0.75rem; color: #64748b; }
    .status-tag {
      font-size: 0.75rem;
      font-weight: 700;
      padding: 0.2rem 0.5rem;
      border-radius: 4px;
    }
    .tag-ok { background: #dcfce7; color: #166534; }
    .tag-error { background: #fee2e2; color: #991b1b; }
    .meta-section {
      border-top: 1px solid #e2e8f0;
      padding-top: 0.75rem;
      margin-bottom: 1.25rem;
      display: flex;
      justify-content: space-between;
    }
    .meta-item { font-size: 0.75rem; }
    .meta-label { color: #64748b; margin-right: 0.25rem; }
    .meta-value { font-weight: 600; color: #0f172a; }
    .details-section {
      background: #f1f5f9;
      border: 1px solid #cbd5e1;
      border-radius: 8px;
      padding: 0.875rem;
      margin-bottom: 1.25rem;
    }
    .details-title {
      font-size: 0.8125rem;
      font-weight: 700;
      color: #334155;
      margin: 0 0 0.5rem 0;
      text-transform: uppercase;
      letter-spacing: 0.05em;
    }
    .details-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 0.5rem;
    }
    .detail-card {
      background: #ffffff;
      padding: 0.5rem;
      border-radius: 6px;
      border: 1px solid #e2e8f0;
    }
    .detail-label {
      display: block;
      font-size: 0.7rem;
      color: #64748b;
    }
    .detail-value {
      font-size: 0.9375rem;
      font-weight: 700;
      color: #0f172a;
    }
    .text-success { color: #16a34a; text-transform: uppercase; }
    .details-loading {
      font-size: 0.8125rem;
      color: #64748b;
      display: flex;
      align-items: center;
      gap: 0.4rem;
    }
    .spinner-small {
      width: 14px;
      height: 14px;
      border: 2px solid #94a3b8;
      border-top-color: #2563eb;
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }
    .error-banner {
      background: #fef2f2;
      border: 1px solid #fecaca;
      color: #991b1b;
      padding: 0.75rem;
      border-radius: 6px;
      font-size: 0.8rem;
      margin-bottom: 1rem;
    }
    .btn-refresh {
      width: 100%;
      height: 48px;
      background: #2563eb;
      color: #ffffff;
      border: none;
      border-radius: 8px;
      font-size: 0.95rem;
      font-weight: 600;
      cursor: pointer;
    }
    .btn-refresh:hover:not(:disabled) { background: #1d4ed8; }
    .btn-refresh:disabled { background: #94a3b8; cursor: not-allowed; }
    @keyframes spin { to { transform: rotate(360deg); } }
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
