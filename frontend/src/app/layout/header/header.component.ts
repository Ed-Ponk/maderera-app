import { Component, OnInit, effect, inject, signal } from '@angular/core';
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
      <div class="header-inner">
        <!-- Brand -->
        <div class="brand" routerLink="/">
          <span class="logo-icon" aria-hidden="true">🪵</span>
          <div class="brand-text">
            <h1>San Judas Tadeo</h1>
            <span class="sub-text">Control de Inventario</span>
          </div>
        </div>

        <!-- Right Actions -->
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
              <a routerLink="/alertas" class="icon-btn" title="Bandeja de alertas">
                <span class="bell-icon" aria-hidden="true">🔔</span>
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
        <nav class="main-nav" aria-label="Navegación principal">
          <div class="nav-inner">
            <!-- User Chip (mobile: hidden, tablet+: visible) -->
            <div class="user-chip">
              <span class="user-name">{{ store.user()?.fullName }}</span>
              <span class="role-badge" [ngClass]="'role-' + store.role()">
                {{ roleLabel() }}
              </span>
            </div>

            <!-- Mobile menu toggle -->
            <button class="mobile-menu-btn" (click)="toggleMobileMenu()" aria-label="Abrir menú de navegación">
              <span class="menu-bar"></span>
              <span class="menu-bar"></span>
              <span class="menu-bar"></span>
            </button>

            <!-- Navigation links -->
            <div class="nav-links" [class.nav-open]="mobileMenuOpen()">
              <a routerLink="/" routerLinkActive="active" [routerLinkActiveOptions]="{ exact: true }" (click)="closeMobileMenu()">
                <span class="nav-icon" aria-hidden="true">🏠</span> Inicio
              </a>
              <a routerLink="/catalogo" routerLinkActive="active" (click)="closeMobileMenu()">
                <span class="nav-icon" aria-hidden="true">📦</span> Catálogo
              </a>
              <a routerLink="/inventario" routerLinkActive="active" (click)="closeMobileMenu()">
                <span class="nav-icon" aria-hidden="true">📊</span> Inventario
              </a>
              <a routerLink="/transferencias" routerLinkActive="active" (click)="closeMobileMenu()">
                <span class="nav-icon" aria-hidden="true">🔄</span> Transferencias
              </a>
              @if (store.canViewCosts()) {
                <a routerLink="/alertas" routerLinkActive="active" (click)="closeMobileMenu()">
                  <span class="nav-icon" aria-hidden="true">🔔</span> Alertas
                </a>
              }
              @if (store.canViewHealthDetails()) {
                <a routerLink="/salud" routerLinkActive="active" (click)="closeMobileMenu()">
                  <span class="nav-icon" aria-hidden="true">💚</span> Salud
                </a>
              }
              @if (store.isOwner()) {
                <a routerLink="/usuarios" routerLinkActive="active" (click)="closeMobileMenu()">
                  <span class="nav-icon" aria-hidden="true">👥</span> Usuarios
                </a>
                <a routerLink="/sedes" routerLinkActive="active" (click)="closeMobileMenu()">
                  <span class="nav-icon" aria-hidden="true">🏢</span> Sedes
                </a>
              }
            </div>
          </div>
        </nav>
      }
    </header>
  `,
  styles: [`
    /* ---- Header Bar ---- */
    .app-header {
      background: var(--header-bg);
      color: var(--text-on-dark);
      position: sticky;
      top: 0;
      z-index: 50;
      box-shadow: 0 1px 3px rgba(0, 0, 0, 0.2);
    }

    .header-inner {
      max-width: var(--content-max-width);
      margin: 0 auto;
      padding: 0 var(--content-padding);
      height: var(--header-height);
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: var(--space-3);
    }

    /* Brand */
    .brand {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      cursor: pointer;
      text-decoration: none;
      color: inherit;
      flex-shrink: 0;
    }
    .logo-icon { font-size: 1.5rem; }
    .brand-text h1 {
      font-size: var(--font-md);
      font-weight: 700;
      line-height: 1.2;
      margin: 0;
    }
    .brand-text .sub-text {
      font-size: var(--font-xs);
      color: var(--gray-400);
      display: block;
    }

    /* Header Actions */
    .header-actions {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .icon-btn {
      position: relative;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 36px;
      height: 36px;
      background: rgba(255, 255, 255, 0.08);
      border: 1px solid rgba(255, 255, 255, 0.12);
      border-radius: var(--radius-md);
      color: var(--text-on-dark);
      text-decoration: none;
      cursor: pointer;
      transition: background var(--transition-fast);
    }
    .icon-btn:hover { background: rgba(255, 255, 255, 0.15); }
    .bell-icon { font-size: 1rem; }

    .unread-badge {
      position: absolute;
      top: -4px;
      right: -4px;
      background: var(--danger-500);
      color: var(--white);
      font-size: 0.6rem;
      font-weight: 700;
      border-radius: var(--radius-full);
      min-width: 16px;
      height: 16px;
      padding: 0 4px;
      display: flex;
      align-items: center;
      justify-content: center;
      border: 2px solid var(--header-bg);
    }

    .pill {
      display: none;
      align-items: center;
      gap: 0.3rem;
      font-size: var(--font-xs);
      font-weight: 600;
      padding: 0.2rem 0.5rem;
      border-radius: var(--radius-full);
    }
    .dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
    }
    .pill-online { background: rgba(34, 197, 94, 0.15); color: #4ade80; }
    .pill-online .dot { background: #4ade80; }
    .pill-degraded { background: rgba(234, 179, 8, 0.15); color: #fbbf24; }
    .pill-degraded .dot { background: #fbbf24; }

    .warehouse-select {
      background: rgba(255, 255, 255, 0.08);
      color: var(--text-on-dark);
      border: 1px solid rgba(255, 255, 255, 0.12);
      border-radius: var(--radius-md);
      height: 36px;
      padding: 0 var(--space-2);
      font-size: var(--font-sm);
      outline: none;
      cursor: pointer;
      max-width: 160px;
      transition: background var(--transition-fast);
    }
    .warehouse-select:hover { background: rgba(255, 255, 255, 0.15); }
    .warehouse-select option { background: var(--gray-800); color: var(--text-on-dark); }

    .btn-logout {
      background: rgba(255, 255, 255, 0.08);
      color: var(--gray-300);
      border: 1px solid rgba(255, 255, 255, 0.12);
      border-radius: var(--radius-md);
      height: 36px;
      padding: 0 var(--space-3);
      font-size: var(--font-sm);
      font-weight: 600;
      cursor: pointer;
      transition: all var(--transition-fast);
    }
    .btn-logout:hover {
      background: rgba(255, 255, 255, 0.15);
      color: var(--white);
    }

    /* ---- Navigation Bar ---- */
    .main-nav {
      background: var(--gray-800);
      border-top: 1px solid rgba(255, 255, 255, 0.06);
    }

    .nav-inner {
      max-width: var(--content-max-width);
      margin: 0 auto;
      padding: 0 var(--content-padding);
      display: flex;
      align-items: center;
      justify-content: space-between;
      min-height: 44px;
      gap: var(--space-3);
    }

    .user-chip {
      display: none;
      align-items: center;
      gap: var(--space-2);
      font-size: var(--font-sm);
      flex-shrink: 0;
    }
    .user-name {
      font-weight: 600;
      color: var(--gray-200);
    }
    .role-badge {
      font-size: var(--font-xs);
      padding: 2px 8px;
      border-radius: var(--radius-sm);
      font-weight: 600;
      text-transform: capitalize;
    }
    .role-dueño { background: rgba(254, 240, 138, 0.2); color: #fef08a; }
    .role-administrativo { background: rgba(191, 219, 254, 0.2); color: #93c5fd; }
    .role-ventas { background: rgba(187, 247, 208, 0.2); color: #86efac; }
    .role-encargado_almacen { background: rgba(233, 213, 255, 0.2); color: #d8b4fe; }

    /* Mobile menu button */
    .mobile-menu-btn {
      display: flex;
      flex-direction: column;
      justify-content: center;
      gap: 4px;
      width: 36px;
      height: 36px;
      padding: 8px;
      background: none;
      border: none;
      cursor: pointer;
    }
    .menu-bar {
      display: block;
      width: 100%;
      height: 2px;
      background: var(--gray-400);
      border-radius: 1px;
      transition: all var(--transition-fast);
    }

    /* Nav links */
    .nav-links {
      display: none;
      flex-direction: column;
      position: absolute;
      top: calc(var(--header-height) + 44px);
      left: 0;
      right: 0;
      background: var(--gray-800);
      padding: var(--space-2) var(--content-padding);
      border-bottom: 1px solid rgba(255, 255, 255, 0.06);
      z-index: 49;
      box-shadow: var(--shadow-lg);
    }
    .nav-links.nav-open {
      display: flex;
    }
    .nav-links a {
      color: var(--gray-400);
      text-decoration: none;
      font-size: var(--font-base);
      font-weight: 500;
      padding: 10px var(--space-3);
      border-radius: var(--radius-md);
      display: flex;
      align-items: center;
      gap: var(--space-2);
      transition: all var(--transition-fast);
    }
    .nav-links a:hover {
      color: var(--gray-200);
      background: rgba(255, 255, 255, 0.06);
    }
    .nav-links a.active {
      color: var(--primary-300);
      background: rgba(37, 99, 235, 0.12);
      font-weight: 600;
    }
    .nav-icon { font-size: var(--font-base); width: 1.2em; text-align: center; }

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

    /* ---- Tablet (≥768px) ---- */
    @media (min-width: 768px) {
      .pill { display: inline-flex; }
      .user-chip { display: flex; }
      .mobile-menu-btn { display: none; }

      .nav-links {
        display: flex;
        flex-direction: row;
        position: static;
        background: none;
        padding: 0;
        border: none;
        box-shadow: none;
        gap: var(--space-1);
        overflow-x: auto;
      }
      .nav-links a {
        font-size: var(--font-sm);
        padding: 6px 10px;
        white-space: nowrap;
      }
      .nav-icon { display: none; }
    }

    /* ---- Desktop (≥1024px) ---- */
    @media (min-width: 1024px) {
      .warehouse-select { max-width: 200px; }
      .nav-links a {
        padding: 6px 14px;
      }
    }
  `]
})
export class HeaderComponent implements OnInit {
  readonly healthService = inject(HealthService);
  readonly store = inject(AuthStore);
  readonly alertsStore = inject(AlertsStore);
  private readonly authService = inject(AuthService);

  readonly mobileMenuOpen = signal(false);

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

  toggleMobileMenu(): void {
    this.mobileMenuOpen.update(v => !v);
  }

  closeMobileMenu(): void {
    this.mobileMenuOpen.set(false);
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
