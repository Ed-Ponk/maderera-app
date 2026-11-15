import { Component, inject, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HealthService } from '../../core/http/health.service';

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
          <!-- Componente 1: Backend API -->
          <div class="service-item">
            <div class="service-info">
              <span class="service-icon">⚡</span>
              <div>
                <strong>Backend REST API</strong>
                <span class="service-type">Go Monolito Modular (:8080)</span>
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

          <!-- Componente 2: PostgreSQL 16 -->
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
            <span class="meta-label">Latencia de Red:</span>
            <span class="meta-value">{{ healthService.health()?.latencyMs ?? 0 }} ms</span>
          </div>
          <div class="meta-item">
            <span class="meta-label">Última Comprobación:</span>
            <span class="meta-value">
              {{ healthService.health()?.checkedAt ? (healthService.health()?.checkedAt | date:'HH:mm:ss') : 'Pendiente' }}
            </span>
          </div>
        </div>

        @if (healthService.error()) {
          <div class="error-banner">
            {{ healthService.error() }}
          </div>
        }

        <!-- Boton de accion táctil -->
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
    .badge-ok {
      background: #dcfce7;
      color: #15803d;
    }
    .badge-error {
      background: #fee2e2;
      color: #b91c1c;
    }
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
    .service-icon {
      font-size: 1.25rem;
    }
    .service-info strong {
      display: block;
      font-size: 0.9rem;
      color: #1e293b;
    }
    .service-type {
      font-size: 0.75rem;
      color: #64748b;
    }
    .status-tag {
      font-size: 0.75rem;
      font-weight: 700;
      padding: 0.2rem 0.5rem;
      border-radius: 4px;
    }
    .tag-ok {
      background: #dcfce7;
      color: #166534;
    }
    .tag-error {
      background: #fee2e2;
      color: #991b1b;
    }
    .meta-section {
      border-top: 1px solid #e2e8f0;
      padding-top: 0.75rem;
      margin-bottom: 1.25rem;
      display: flex;
      justify-content: space-between;
    }
    .meta-item {
      font-size: 0.75rem;
    }
    .meta-label {
      color: #64748b;
      margin-right: 0.25rem;
    }
    .meta-value {
      font-weight: 600;
      color: #0f172a;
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
      background: #2563eb;
      color: #ffffff;
      padding: 0.75rem 1rem;
      border-radius: 8px;
      font-size: 0.95rem;
      font-weight: 600;
      display: flex;
      justify-content: center;
      align-items: center;
      transition: background 0.15s ease-in-out;
    }
    .btn-refresh:hover:not(:disabled) {
      background: #1d4ed8;
    }
    .btn-refresh:disabled {
      background: #94a3b8;
      cursor: not-allowed;
    }
  `]
})
export class HealthComponent implements OnInit {
  readonly healthService = inject(HealthService);

  ngOnInit(): void {
    this.refreshHealth();
  }

  refreshHealth(): void {
    this.healthService.checkHealth().subscribe();
  }
}
