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
      background: var(--header-bg);
      color: var(--text-on-dark);
      padding: var(--space-4);
    }
    .splash-content {
      text-align: center;
      max-width: 320px;
    }
    .splash-logo {
      font-size: 3.5rem;
      display: block;
      margin-bottom: var(--space-3);
    }
    h2 {
      font-size: var(--font-xl);
      font-weight: 700;
      margin: 0 0 var(--space-6) 0;
      color: var(--gray-50);
    }
    .splash-loader {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: var(--space-3);
    }
    .splash-loader p {
      margin: 0;
      font-size: var(--font-base);
      color: var(--gray-400);
    }
    .spinner {
      width: 28px;
      height: 28px;
      border: 3px solid rgba(255, 255, 255, 0.15);
      border-top-color: var(--primary-400);
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }
    .app-layout {
      display: flex;
      flex-direction: column;
      min-height: 100vh;
      background: var(--surface-bg);
    }
    .app-content {
      flex: 1;
      padding: var(--content-padding);
      padding-bottom: var(--space-8);
      width: 100%;
      max-width: var(--content-max-width);
      margin: 0 auto;
    }
  `]
})
export class AppComponent {
  readonly store = inject(AuthStore);
}
