import { Component, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { AuthService } from '../../core/services/auth.service';
import { PASSWORD_POLICY, validatePasswordPolicy } from '../../core/constants/password-policy.constant';
import { getAuthErrorMessage } from '../../core/utils/auth-error-mapper';

@Component({
  selector: 'app-change-password',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="pwd-container">
      <div class="pwd-card">
        <div class="pwd-header">
          <div class="icon-badge">🔐</div>
          <h1>Cambio Obligatorio de Contraseña</h1>
          <p class="subtitle">
            Por seguridad de la empresa, debes cambiar tu clave temporal antes de continuar.
          </p>
        </div>

        <form (ngSubmit)="onSubmit()" class="pwd-form">
          <div class="form-group">
            <label for="currentPassword">Contraseña actual / temporal</label>
            <input
              id="currentPassword"
              name="currentPassword"
              type="password"
              autocomplete="current-password"
              required
              [(ngModel)]="currentPassword"
              placeholder="Ingresa tu clave actual"
              class="form-control"
            />
          </div>

          <div class="form-group">
            <label for="newPassword">Nueva contraseña</label>
            <input
              id="newPassword"
              name="newPassword"
              type="password"
              autocomplete="new-password"
              required
              [(ngModel)]="newPassword"
              placeholder="Mínimo 12 caracteres, mayúscula, minúscula, número y símbolo"
              class="form-control"
            />
          </div>

          <div class="form-group">
            <label for="confirmPassword">Confirmar nueva contraseña</label>
            <input
              id="confirmPassword"
              name="confirmPassword"
              type="password"
              autocomplete="new-password"
              required
              [(ngModel)]="confirmPassword"
              placeholder="Vuelve a escribir la nueva clave"
              class="form-control"
            />
          </div>

          <div class="policy-card">
            <p class="policy-title">Requisitos de la contraseña:</p>
            <ul>
              <li [class.valid]="hasMinLength()">Al menos {{ minLength }} caracteres</li>
              <li [class.valid]="hasUpper()">Al menos una letra mayúscula</li>
              <li [class.valid]="hasLower()">Al menos una letra minúscula</li>
              <li [class.valid]="hasDigit()">Al menos un número</li>
              <li [class.valid]="hasSymbol()">Al menos un símbolo (ej. !&#64;#$%^&*)</li>
              <li [class.valid]="passwordsMatch() && confirmPassword.length > 0">Las contraseñas coinciden</li>
            </ul>
          </div>

          @if (errorMessage()) {
            <div class="error-banner" role="alert">
              {{ errorMessage() }}
            </div>
          }

          <button
            type="submit"
            class="btn-primary"
            [disabled]="isLoading() || !isFormValid()"
          >
            @if (isLoading()) {
              <span class="spinner"></span> Guardando contraseña...
            } @else {
              Actualizar contraseña
            }
          </button>
        </form>
      </div>
    </div>
  `,
  styles: [`
    .pwd-container {
      display: flex;
      justify-content: center;
      align-items: center;
      min-height: calc(100vh - 120px);
      padding: 1rem;
      background-color: #f7f9fa;
    }
    .pwd-card {
      width: 100%;
      max-width: 440px;
      background: #ffffff;
      border-radius: 12px;
      padding: 2rem;
      box-shadow: 0 4px 16px rgba(0, 0, 0, 0.08);
      border: 1px solid #e1e4e8;
    }
    .pwd-header {
      text-align: center;
      margin-bottom: 1.5rem;
    }
    .icon-badge {
      font-size: 2.5rem;
      margin-bottom: 0.5rem;
    }
    h1 {
      font-size: 1.25rem;
      color: #2c3e50;
      margin: 0 0 0.5rem 0;
      font-weight: 700;
    }
    .subtitle {
      color: #64748b;
      font-size: 0.875rem;
      line-height: 1.4;
      margin: 0;
    }
    .pwd-form {
      display: flex;
      flex-direction: column;
      gap: 1rem;
    }
    .form-group {
      display: flex;
      flex-direction: column;
      gap: 0.35rem;
    }
    label {
      font-size: 0.875rem;
      font-weight: 600;
      color: #34495e;
    }
    .form-control {
      width: 100%;
      height: 48px;
      padding: 0 0.875rem;
      font-size: 1rem;
      border: 1px solid #cbd5e1;
      border-radius: 8px;
      outline: none;
      box-sizing: border-box;
    }
    .form-control:focus {
      border-color: #2b6cb0;
      box-shadow: 0 0 0 3px rgba(43, 108, 176, 0.15);
    }
    .policy-card {
      background-color: #f8fafc;
      border: 1px solid #e2e8f0;
      border-radius: 8px;
      padding: 0.75rem 1rem;
      font-size: 0.8125rem;
    }
    .policy-title {
      font-weight: 600;
      color: #475569;
      margin: 0 0 0.25rem 0;
    }
    ul {
      margin: 0;
      padding-left: 1.25rem;
      color: #64748b;
    }
    li.valid {
      color: #16a34a;
      font-weight: 600;
      list-style-type: '✓ ';
    }
    .error-banner {
      background-color: #fee2e2;
      color: #991b1b;
      padding: 0.75rem 1rem;
      border-radius: 8px;
      font-size: 0.875rem;
      border-left: 4px solid #ef4444;
    }
    .btn-primary {
      height: 48px;
      background-color: #2b6cb0;
      color: #ffffff;
      border: none;
      border-radius: 8px;
      font-size: 1rem;
      font-weight: 600;
      cursor: pointer;
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 0.5rem;
    }
    .btn-primary:disabled {
      background-color: #94a3b8;
      cursor: not-allowed;
    }
    .spinner {
      width: 18px;
      height: 18px;
      border: 2px solid rgba(255, 255, 255, 0.4);
      border-radius: 50%;
      border-top-color: #ffffff;
      animation: spin 0.8s linear infinite;
    }
    @keyframes spin {
      to { transform: rotate(360deg); }
    }
  `]
})
export class ChangePasswordComponent {
  private readonly authService = inject(AuthService);

  readonly minLength = PASSWORD_POLICY.minLength;

  currentPassword = '';
  newPassword = '';
  confirmPassword = '';
  isLoading = signal(false);
  errorMessage = signal<string | null>(null);

  hasMinLength(): boolean {
    return this.newPassword.length >= PASSWORD_POLICY.minLength;
  }

  hasUpper(): boolean {
    return /[A-Z]/.test(this.newPassword);
  }

  hasLower(): boolean {
    return /[a-z]/.test(this.newPassword);
  }

  hasDigit(): boolean {
    return /[0-9]/.test(this.newPassword);
  }

  hasSymbol(): boolean {
    return /[\p{P}\p{S}]/u.test(this.newPassword);
  }

  passwordsMatch(): boolean {
    return this.newPassword.length > 0 && this.newPassword === this.confirmPassword;
  }

  isFormValid(): boolean {
    const policyResult = validatePasswordPolicy(this.newPassword);
    return (
      this.currentPassword.trim().length > 0 &&
      policyResult.valid &&
      this.passwordsMatch() &&
      this.confirmPassword.length > 0
    );
  }

  onSubmit(): void {
    if (!this.isFormValid()) return;

    this.isLoading.set(true);
    this.errorMessage.set(null);

    this.authService.changePassword(this.currentPassword, this.newPassword).subscribe({
      next: () => {
        this.isLoading.set(false);
      },
      error: (err) => {
        this.isLoading.set(false);
        this.errorMessage.set(getAuthErrorMessage(err, 'change-password'));
      }
    });
  }
}
