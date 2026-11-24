import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';
import { getAuthErrorMessage } from '../../core/utils/auth-error-mapper';

@Component({
  selector: 'app-login',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="login-wrapper">
      <div class="login-card">
        <!-- Encabezado con Logo Vectorial de Marca -->
        <header class="login-header">
          <div class="brand-badge" aria-hidden="true">
            <svg
              class="brand-icon"
              viewBox="0 0 48 48"
              fill="none"
              xmlns="http://www.w3.org/2000/svg"
            >
              <rect width="48" height="48" rx="12" fill="#1B4332" />
              <!-- Tablones de madera estilizados en perspectiva -->
              <path
                d="M12 34L24 38L36 34V30L24 34L12 30V34Z"
                fill="#D97706"
              />
              <path
                d="M12 26L24 30L36 26V22L24 26L12 22V26Z"
                fill="#B45309"
              />
              <path
                d="M12 18L24 22L36 18L24 14L12 18Z"
                fill="#FBBF24"
              />
              <path
                d="M24 14V38"
                stroke="#1B4332"
                stroke-width="1.5"
                stroke-linecap="round"
              />
            </svg>
          </div>
          <h1 class="brand-title">San Judas Tadeo</h1>
          <p class="brand-subtitle">Control de Inventario y Trazabilidad</p>
        </header>

        <!-- Formulario Principal -->
        <form (ngSubmit)="onSubmit()" class="login-form" novalidate>
          <!-- Campo Correo -->
          <div class="form-field">
            <label for="email" class="field-label">Correo electrónico</label>
            <div class="input-container">
              <input
                id="email"
                name="email"
                type="email"
                inputmode="email"
                autocomplete="username"
                autocapitalize="none"
                spellcheck="false"
                required
                [(ngModel)]="email"
                placeholder="ejemplo@madererasjt.pe"
                class="field-input"
              />
            </div>
          </div>

          <!-- Campo Contraseña con Mostrar/Ocultar -->
          <div class="form-field">
            <label for="password" class="field-label">Contraseña</label>
            <div class="input-container password-container">
              <input
                id="password"
                name="password"
                [type]="showPassword() ? 'text' : 'password'"
                autocomplete="current-password"
                required
                [(ngModel)]="password"
                placeholder="Ingresa tu contraseña"
                class="field-input password-input"
              />
              <button
                type="button"
                class="toggle-pwd-btn"
                (click)="togglePasswordVisibility()"
                [attr.aria-label]="showPassword() ? 'Ocultar contraseña' : 'Ver contraseña'"
              >
                @if (showPassword()) {
                  <!-- Icono Ojo Tachado (Ocultar) -->
                  <svg
                    class="eye-icon"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24" />
                    <line x1="1" y1="1" x2="23" y2="23" />
                  </svg>
                } @else {
                  <!-- Icono Ojo Abierto (Mostrar) -->
                  <svg
                    class="eye-icon"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
                    <circle cx="12" cy="12" r="3" />
                  </svg>
                }
              </button>
            </div>
          </div>

          <!-- Banner de Errores Unificados -->
          @if (errorMessage()) {
            <div class="error-banner" role="alert">
              <svg
                class="error-icon"
                viewBox="0 0 20 20"
                fill="currentColor"
                aria-hidden="true"
              >
                <path
                  fill-rule="evenodd"
                  d="M18 10a8 8 0 11-16 0 8 8 0 0116 0zm-7 4a1 1 0 11-2 0 1 1 0 012 0zm-1-9a1 1 0 00-1 1v4a1 1 0 102 0V6a1 1 0 00-1-1z"
                  clip-rule="evenodd"
                />
              </svg>
              <span class="error-text">{{ errorMessage() }}</span>
            </div>
          }

          <!-- Botón de Envío Táctil Primario -->
          <button
            type="submit"
            class="btn-primary"
            [disabled]="isLoading() || !email || !password"
          >
            @if (isLoading()) {
              <span class="spinner" aria-hidden="true"></span>
              <span>Iniciando sesión...</span>
            } @else {
              <span>Ingresar al sistema</span>
            }
          </button>
        </form>

        <footer class="login-footer">
          <p class="footer-note">Acceso autorizado para personal de sedes y administración</p>
        </footer>
      </div>
    </div>
  `,
  styles: [`
    .login-wrapper {
      display: flex;
      justify-content: center;
      align-items: center;
      min-height: calc(100vh - 80px);
      padding: 1.25rem 1rem;
      background-color: #f8fafc;
      box-sizing: border-box;
    }

    .login-card {
      width: 100%;
      max-width: 420px;
      background: #ffffff;
      border-radius: 16px;
      padding: 2.25rem 2rem;
      box-shadow: 0 10px 25px -5px rgba(15, 23, 42, 0.08), 0 8px 10px -6px rgba(15, 23, 42, 0.04);
      border: 1px solid #e2e8f0;
      box-sizing: border-box;
      transition: box-shadow 0.2s ease;
    }

    /* Encabezado */
    .login-header {
      text-align: center;
      margin-bottom: 2rem;
    }

    .brand-badge {
      display: inline-flex;
      justify-content: center;
      align-items: center;
      margin-bottom: 0.875rem;
    }

    .brand-icon {
      width: 56px;
      height: 56px;
      filter: drop-shadow(0 4px 6px rgba(27, 67, 50, 0.15));
    }

    .brand-title {
      font-size: 1.45rem;
      font-weight: 700;
      color: #0f172a;
      letter-spacing: -0.025em;
      margin: 0 0 0.35rem 0;
    }

    .brand-subtitle {
      font-size: 0.875rem;
      color: #64748b;
      margin: 0;
      font-weight: 400;
    }

    /* Formulario */
    .login-form {
      display: flex;
      flex-direction: column;
      gap: 1.25rem;
    }

    .form-field {
      display: flex;
      flex-direction: column;
      gap: 0.45rem;
    }

    .field-label {
      font-size: 0.875rem;
      font-weight: 600;
      color: #334155;
    }

    .input-container {
      position: relative;
      display: flex;
      align-items: center;
      width: 100%;
    }

    /* Campos grandes táctiles (52px, sin auto-zoom en iOS) */
    .field-input {
      width: 100%;
      height: 52px;
      padding: 0 1rem;
      font-size: 1rem;
      line-height: 1.5;
      color: #0f172a;
      background-color: #ffffff;
      border: 1.5px solid #cbd5e1;
      border-radius: 10px;
      outline: none;
      box-sizing: border-box;
      transition: border-color 0.15s ease, box-shadow 0.15s ease;
    }

    .field-input::placeholder {
      color: #94a3b8;
    }

    .field-input:focus {
      border-color: #1b4332;
      box-shadow: 0 0 0 3px rgba(27, 67, 50, 0.15);
    }

    .password-input {
      padding-right: 3.25rem;
    }

    /* Botón Mostrar/Ocultar con área táctil cómoda (44x44px) */
    .toggle-pwd-btn {
      position: absolute;
      right: 4px;
      top: 50%;
      transform: translateY(-50%);
      width: 44px;
      height: 44px;
      display: flex;
      align-items: center;
      justify-content: center;
      background: transparent;
      border: none;
      border-radius: 8px;
      color: #64748b;
      cursor: pointer;
      padding: 0;
      transition: color 0.15s ease, background-color 0.15s ease;
    }

    .toggle-pwd-btn:hover {
      color: #0f172a;
      background-color: #f1f5f9;
    }

    .eye-icon {
      width: 20px;
      height: 20px;
    }

    /* Banner de Errores Unificados */
    .error-banner {
      display: flex;
      align-items: flex-start;
      gap: 0.65rem;
      background-color: #fef2f2;
      color: #991b1b;
      border: 1px solid #fecaca;
      border-left: 4px solid #dc2626;
      border-radius: 8px;
      padding: 0.875rem 1rem;
      font-size: 0.875rem;
      line-height: 1.4;
      animation: fadeIn 0.2s ease-in-out;
    }

    .error-icon {
      width: 20px;
      height: 20px;
      flex-shrink: 0;
      color: #dc2626;
      margin-top: 1px;
    }

    .error-text {
      flex: 1;
    }

    @keyframes fadeIn {
      from { opacity: 0; transform: translateY(-4px); }
      to { opacity: 1; transform: translateY(0); }
    }

    /* Botón de Acción Principal */
    .btn-primary {
      width: 100%;
      height: 52px;
      background-color: #1b4332;
      color: #ffffff;
      border: none;
      border-radius: 10px;
      font-size: 1rem;
      font-weight: 600;
      letter-spacing: 0.01em;
      cursor: pointer;
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 0.625rem;
      margin-top: 0.5rem;
      box-shadow: 0 4px 10px rgba(27, 67, 50, 0.2);
      transition: background-color 0.15s ease, transform 0.1s ease, box-shadow 0.15s ease;
    }

    .btn-primary:hover:not(:disabled) {
      background-color: #143326;
      box-shadow: 0 6px 14px rgba(27, 67, 50, 0.25);
    }

    .btn-primary:active:not(:disabled) {
      transform: scale(0.99);
    }

    .btn-primary:disabled {
      background-color: #94a3b8;
      box-shadow: none;
      cursor: not-allowed;
      opacity: 0.85;
    }

    .spinner {
      width: 18px;
      height: 18px;
      border: 2px solid rgba(255, 255, 255, 0.35);
      border-radius: 50%;
      border-top-color: #ffffff;
      animation: spin 0.8s linear infinite;
    }

    @keyframes spin {
      to { transform: rotate(360deg); }
    }

    .login-footer {
      margin-top: 1.75rem;
      text-align: center;
      border-top: 1px solid #f1f5f9;
      padding-top: 1.25rem;
    }

    .footer-note {
      font-size: 0.775rem;
      color: #94a3b8;
      margin: 0;
      line-height: 1.35;
    }

    /* Adaptación Mobile-First */
    @media (max-width: 480px) {
      .login-wrapper {
        padding: 0;
        background-color: #ffffff;
      }
      .login-card {
        border: none;
        border-radius: 0;
        box-shadow: none;
        padding: 2.5rem 1.25rem 2rem 1.25rem;
      }
      .brand-title {
        font-size: 1.35rem;
      }
    }
  `]
})
export class LoginComponent {
  private readonly authService = inject(AuthService);
  private readonly router = inject(Router);

  email = '';
  password = '';
  showPassword = signal(false);
  isLoading = signal(false);
  errorMessage = signal<string | null>(null);

  togglePasswordVisibility(): void {
    this.showPassword.update((v) => !v);
  }

  onSubmit(): void {
    if (!this.email || !this.password) return;

    this.isLoading.set(true);
    this.errorMessage.set(null);

    this.authService.login(this.email, this.password).subscribe({
      next: () => {
        this.isLoading.set(false);
      },
      error: (err) => {
        this.isLoading.set(false);
        this.errorMessage.set(getAuthErrorMessage(err, 'login'));
      }
    });
  }
}
