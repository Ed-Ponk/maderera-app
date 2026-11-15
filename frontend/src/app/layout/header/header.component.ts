import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HealthService } from '../../core/http/health.service';

@Component({
  selector: 'app-header',
  standalone: true,
  imports: [CommonModule],
  template: `
    <header class="app-header">
      <div class="header-container">
        <div class="brand">
          <span class="logo-icon">🪵</span>
          <div class="brand-text">
            <h1>San Judas Tadeo</h1>
            <span class="sub-text">Control de Inventario</span>
          </div>
        </div>
        <div class="status-indicator">
          @if (healthService.health()?.status === 'ok') {
            <span class="pill pill-online">
              <span class="dot"></span> Online
            </span>
          } @else if (healthService.health()?.status === 'degraded') {
            <span class="pill pill-degraded">
              <span class="dot"></span> Degradado
            </span>
          } @else {
            <span class="pill pill-unknown">
              <span class="dot"></span> Conectando...
            </span>
          }
        </div>
      </div>
    </header>
  `,
  styles: [`
    .app-header {
      background: #1e293b;
      color: #ffffff;
      padding: 0.75rem 1rem;
      border-bottom: 2px solid #334155;
      position: sticky;
      top: 0;
      z-index: 50;
      box-shadow: 0 2px 4px rgba(0,0,0,0.1);
    }
    .header-container {
      max-width: 480px;
      margin: 0 auto;
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 0.5rem;
    }
    .logo-icon {
      font-size: 1.5rem;
    }
    .brand-text h1 {
      font-size: 1rem;
      font-weight: 700;
      line-height: 1.2;
    }
    .brand-text .sub-text {
      font-size: 0.75rem;
      color: #94a3b8;
    }
    .pill {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      font-size: 0.75rem;
      font-weight: 600;
      padding: 0.25rem 0.5rem;
      border-radius: 9999px;
    }
    .dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
    }
    .pill-online {
      background: #064e3b;
      color: #34d399;
    }
    .pill-online .dot {
      background: #34d399;
    }
    .pill-degraded {
      background: #78350f;
      color: #fbbf24;
    }
    .pill-degraded .dot {
      background: #fbbf24;
    }
    .pill-unknown {
      background: #334155;
      color: #cbd5e1;
    }
    .pill-unknown .dot {
      background: #cbd5e1;
    }
  `]
})
export class HeaderComponent {
  readonly healthService = inject(HealthService);
}
