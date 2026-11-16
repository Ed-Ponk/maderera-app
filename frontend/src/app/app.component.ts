import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterOutlet } from '@angular/router';
import { HeaderComponent } from './layout/header/header.component';
import { AuthStore } from './core/state/auth.store';

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [CommonModule, RouterOutlet, HeaderComponent],
  template: `
    @if (store.isInitializing()) {
      <div class="splash-screen">
        <div class="splash-content">
          <span class="splash-logo">🪵</span>
          <h2>Maderera San Judas Tadeo</h2>
          <div class="splash-loader">
            <span class="spinner"></span>
            <p>Iniciando sesión segura...</p>
          </div>
        </div>
      </div>
    } @else {
      <div class="app-layout">
        <app-header></app-header>
        <main class="app-content">
          <router-outlet></router-outlet>
        </main>
      </div>
    }
  `,
  styles: [`
    .splash-screen {
      display: flex;
      justify-content: center;
      align-items: center;
      min-height: 100vh;
      background: #1e293b;
      color: #ffffff;
      padding: 1rem;
    }
    .splash-content {
      text-align: center;
      max-width: 320px;
    }
    .splash-logo {
      font-size: 3.5rem;
      display: block;
      margin-bottom: 0.75rem;
    }
    h2 {
      font-size: 1.25rem;
      font-weight: 700;
      margin: 0 0 1.5rem 0;
      color: #f8fafc;
    }
    .splash-loader {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 0.75rem;
    }
    .splash-loader p {
      margin: 0;
      font-size: 0.875rem;
      color: #94a3b8;
    }
    .spinner {
      width: 24px;
      height: 24px;
      border: 3px solid rgba(255, 255, 255, 0.2);
      border-top-color: #38bdf8;
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }
    @keyframes spin {
      to { transform: rotate(360deg); }
    }
    .app-layout {
      display: flex;
      flex-direction: column;
      min-height: 100vh;
      background: #f8fafc;
    }
    .app-content {
      flex: 1;
      padding-bottom: 2rem;
    }
  `]
})
export class AppComponent {
  readonly store = inject(AuthStore);
}
