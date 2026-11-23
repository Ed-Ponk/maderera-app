import { Component, OnInit, effect, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule } from '@angular/router';
import { HealthService } from '../../core/http/health.service';
import { AuthStore } from '../../core/state/auth.store';
import { AuthService } from '../../core/services/auth.service';
import { AlertsStore } from '../../core/state/alerts.store';
import { Warehouse } from '../../core/models/warehouse.models';

@Component({
  selector: 'app-header',
  standalone: true,
  imports: [CommonModule, RouterModule],
  template: `
    <header class="app-header">
      <div class="header-main">
        <div class="brand" routerLink="/">
          <span class="logo-icon">🪵</span>
          <div class="brand-text">
            <h1>San Judas Tadeo</h1>
            <span class="sub-text">Control de Inventario</span>
          </div>
        </div>

        <div class="header-actions">
          @if (healthService.health()?.status === 'ok') {
            <span class="pill pill-online" title="Sistema operativo">
              <span class="dot"></span> Online
            </span>
          } @else if (healthService.health()?.status === 'degraded') {
            <span class="pill pill-degraded" title="Sistema degradado">
              <span class="dot"></span> Degradado
            </span>
          }

          @if (store.isAuthenticated()) {
            @if (store.canViewCosts()) {
              <a routerLink="/alertas" class="bell-btn" title="Bandeja de alertas">
                <span class="bell-icon">🔔</span>
                @if (alertsStore.unreadCount() > 0) {
                  <span class="unread-badge">{{ alertsStore.unreadCount() > 99 ? '99+' : alertsStore.unreadCount() }}</span>
                }
              </a>
            }

            <div class="warehouse-selector-wrapper">
              <label for="wh-select" class="sr-only">Sede activa</label>
              <select
                id="wh-select"
                class="warehouse-select"
                [value]="store.activeWarehouse()?.id"
                (change)="onWarehouseChange($event)"
              >
                @for (wh of store.availableWarehouses(); track wh.id) {
                  <option [value]="wh.id">
                    📍 {{ wh.name }}{{ wh.is_main ? ' (Principal)' : '' }}
                  </option>
                }
              </select>
            </div>

            <button class="btn-logout" (click)="onLogout()" title="Cerrar sesión">
              Salir
            </button>
          }
        </div>
      </div>

      @if (store.isAuthenticated() && !store.mustChangePassword()) {
        <nav class="sub-nav">
          <div class="user-chip">
            <span class="user-name">{{ store.user()?.fullName }}</span>
            <span class="role-badge" [ngClass]="'role-' + store.role()">
              {{ roleLabel() }}
            </span>
          </div>

          <div class="nav-links">
            <a routerLink="/" routerLinkActive="active" [routerLinkActiveOptions]="{ exact: true }">Inicio</a>
            <a routerLink="/catalogo" routerLinkActive="active">Catálogo</a>
            <a routerLink="/inventario" routerLinkActive="active">Inventario</a>
            <a routerLink="/transferencias" routerLinkActive="active">Transferencias</a>
            @if (store.canViewCosts()) {
              <a routerLink="/alertas" routerLinkActive="active">Alertas</a>
            }
            @if (store.canViewHealthDetails()) {
              <a routerLink="/salud" routerLinkActive="active">Salud</a>
            }
            @if (store.isOwner()) {
              <a routerLink="/usuarios" routerLinkActive="active">Usuarios</a>
              <a routerLink="/sedes" routerLinkActive="active">Sedes</a>
            }
          </div>
        </nav>
      }
    </header>
  `,
  styles: [`
    .app-header {
      background: #1e293b;
      color: #ffffff;
      padding: 0.5rem 1rem;
      border-bottom: 2px solid #334155;
      position: sticky;
      top: 0;
      z-index: 50;
      box-shadow: 0 2px 4px rgba(0,0,0,0.1);
    }
    .header-main {
      max-width: 600px;
      margin: 0 auto;
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 0.5rem;
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      cursor: pointer;
      text-decoration: none;
      color: inherit;
    }
    .logo-icon {
      font-size: 1.5rem;
    }
    .brand-text h1 {
      font-size: 1rem;
      font-weight: 700;
      line-height: 1.2;
      margin: 0;
    }
    .brand-text .sub-text {
      font-size: 0.7rem;
      color: #94a3b8;
    }
    .header-actions {
      display: flex;
      align-items: center;
      gap: 0.5rem;
    }
    .bell-btn {
      position: relative;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 36px;
      height: 36px;
      background: #0f172a;
      border: 1px solid #475569;
      border-radius: 6px;
      color: #f8fafc;
      text-decoration: none;
      cursor: pointer;
    }
    .bell-btn:hover {
      background: #334155;
    }
    .bell-icon {
      font-size: 1.1rem;
    }
    .unread-badge {
      position: absolute;
      top: -4px;
      right: -4px;
      background: #ef4444;
      color: #ffffff;
      font-size: 0.65rem;
      font-weight: 700;
      border-radius: 9999px;
      min-width: 16px;
      height: 16px;
      padding: 0 4px;
      display: flex;
      align-items: center;
      justify-content: center;
      border: 1px solid #1e293b;
    }
    .warehouse-select {
      background: #0f172a;
      color: #f8fafc;
      border: 1px solid #475569;
      border-radius: 6px;
      height: 36px; /* Apto para touch */
      padding: 0 0.5rem;
      font-size: 0.8125rem;
      outline: none;
      cursor: pointer;
    }
    .btn-logout {
      background: #334155;
      color: #f1f5f9;
      border: 1px solid #475569;
      border-radius: 6px;
      height: 36px;
      padding: 0 0.75rem;
      font-size: 0.8125rem;
      font-weight: 600;
      cursor: pointer;
    }
    .btn-logout:hover {
      background: #475569;
    }
    .pill {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      font-size: 0.75rem;
      font-weight: 600;
      padding: 0.2rem 0.5rem;
      border-radius: 9999px;
    }
    .dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
    }
    .pill-online { background: #064e3b; color: #34d399; }
    .pill-online .dot { background: #34d399; }
    .pill-degraded { background: #78350f; color: #fbbf24; }
    .pill-degraded .dot { background: #fbbf24; }
    .sub-nav {
      max-width: 600px;
      margin: 0.5rem auto 0 auto;
      padding-top: 0.5rem;
      border-top: 1px solid #334155;
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 0.5rem;
    }
    .user-chip {
      display: flex;
      align-items: center;
      gap: 0.4rem;
      font-size: 0.8125rem;
    }
    .user-name {
      font-weight: 600;
      color: #e2e8f0;
    }
    .role-badge {
      font-size: 0.7rem;
      padding: 0.15rem 0.45rem;
      border-radius: 4px;
      font-weight: 600;
      text-transform: capitalize;
    }
    .role-dueño { background: #854d0e; color: #fef08a; }
    .role-administrativo { background: #1e3a8a; color: #bfdbfe; }
    .role-ventas { background: #14532d; color: #bbf7d0; }
    .role-encargado_almacen { background: #4c1d95; color: #e9d5ff; }
    .nav-links {
      display: flex;
      gap: 0.75rem;
    }
    .nav-links a {
      color: #94a3b8;
      text-decoration: none;
      font-size: 0.875rem;
      font-weight: 500;
      padding: 0.2rem 0.4rem;
      border-radius: 4px;
    }
    .nav-links a.active {
      color: #38bdf8;
      background: #0f172a;
      font-weight: 600;
    }
    .sr-only {
      position: absolute;
      width: 1px;
      height: 1px;
      padding: 0;
      margin: -1px;
      overflow: hidden;
      clip: rect(0, 0, 0, 0);
      border: 0;
    }
  `]
})
export class HeaderComponent implements OnInit {
  readonly healthService = inject(HealthService);
  readonly store = inject(AuthStore);
  readonly alertsStore = inject(AlertsStore);
  private readonly authService = inject(AuthService);

  constructor() {
    effect(() => {
      if (this.store.isAuthenticated() && this.store.canViewCosts()) {
        this.store.activeWarehouse();
        this.alertsStore.loadUnreadCount();
      }
    });
  }

  ngOnInit(): void {
    if (this.store.isAuthenticated() && this.store.canViewCosts()) {
      this.alertsStore.loadUnreadCount();
    }
  }

  roleLabel(): string {
    const r = this.store.role();
    switch (r) {
      case 'dueño': return 'Dueño';
      case 'administrativo': return 'Administrativo';
      case 'ventas': return 'Ventas';
      case 'encargado_almacen': return 'Encargado de almacén';
      default: return '';
    }
  }

  onWarehouseChange(event: Event): void {
    const select = event.target as HTMLSelectElement;
    const selectedID = select.value;
    const wh = this.store.availableWarehouses().find(w => w.id === selectedID);
    if (wh) {
      this.store.setActiveWarehouse(wh);
    }
  }

  onLogout(): void {
    this.authService.logout().subscribe();
  }
}
