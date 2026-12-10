import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, throwError } from 'rxjs';
import { ChangePasswordComponent } from './change-password.component';
import { AuthService } from '../../core/services/auth.service';
import { PASSWORD_POLICY } from '../../core/constants/password-policy.constant';

describe('ChangePasswordComponent - Política de Contraseña y Manejo de Errores con TestBed', () => {
  let component: ChangePasswordComponent;
  let fixture: ComponentFixture<ChangePasswordComponent>;
  let authServiceMock: { changePassword: Mock };

  beforeEach(async () => {
    authServiceMock = {
      changePassword: vi.fn().mockReturnValue(of({
        access_token: 'new-jwt-token',
        user: {
          id: 'u1',
          email: 'user@sjt.pe',
          full_name: 'Usuario',
          role: 'ventas',
          must_change_password: false,
          warehouses: []
        }
      }))
    };

    await TestBed.configureTestingModule({
      imports: [ChangePasswordComponent],
      providers: [
        provideRouter([]),
        { provide: AuthService, useValue: authServiceMock }
      ]
    }).compileComponents();

    fixture = TestBed.createComponent(ChangePasswordComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('debe crearse correctamente con botón deshabilitado inicialmente', () => {
    expect(component).toBeTruthy();
    expect(component.minLength).toBe(12);
    expect(PASSWORD_POLICY.minLength).toBe(12);
    const submitBtn: HTMLButtonElement = fixture.nativeElement.querySelector('button[type="submit"]');
    expect(submitBtn.disabled).toBe(true);
  });

  it('mantiene el formulario inválido y botón deshabilitado si la clave tiene menos de 12 caracteres', () => {
    component.currentPassword = 'ClaveActual2026!';
    component.newPassword = 'Corta1!'; // 7 caracteres
    component.confirmPassword = 'Corta1!';
    fixture.detectChanges();

    expect(component.hasMinLength()).toBe(false);
    expect(component.isFormValid()).toBe(false);
    const submitBtn: HTMLButtonElement = fixture.nativeElement.querySelector('button[type="submit"]');
    expect(submitBtn.disabled).toBe(true);
  });

  it('mantiene el formulario inválido si falta mayúscula, minúscula, número o símbolo', () => {
    component.currentPassword = 'ClaveActual2026!';

    // Falta símbolo
    component.newPassword = 'SinSimbolo2026';
    component.confirmPassword = 'SinSimbolo2026';
    expect(component.hasSymbol()).toBe(false);
    expect(component.isFormValid()).toBe(false);

    // Falta número
    component.newPassword = 'SinNumeroSeguro!';
    component.confirmPassword = 'SinNumeroSeguro!';
    expect(component.hasDigit()).toBe(false);
    expect(component.isFormValid()).toBe(false);

    // Falta mayúscula
    component.newPassword = 'sinmayuscula2026!';
    component.confirmPassword = 'sinmayuscula2026!';
    expect(component.hasUpper()).toBe(false);
    expect(component.isFormValid()).toBe(false);

    // Falta minúscula
    component.newPassword = 'SINMINUSCULA2026!';
    component.confirmPassword = 'SINMINUSCULA2026!';
    expect(component.hasLower()).toBe(false);
    expect(component.isFormValid()).toBe(false);
  });

  it('mantiene el formulario inválido si las contraseñas no coinciden', () => {
    component.currentPassword = 'ClaveActual2026!';
    component.newPassword = 'NuevaClaveValida2026!';
    component.confirmPassword = 'OtraClaveDistinta2026!';
    fixture.detectChanges();

    expect(component.passwordsMatch()).toBe(false);
    expect(component.isFormValid()).toBe(false);
  });

  it('habilita el formulario cuando cumple todos los requisitos de la política de 12 caracteres', () => {
    component.currentPassword = 'ClaveActual2026!';
    component.newPassword = 'NuevaClaveValida2026!';
    component.confirmPassword = 'NuevaClaveValida2026!';
    fixture.detectChanges();

    expect(component.hasMinLength()).toBe(true);
    expect(component.hasUpper()).toBe(true);
    expect(component.hasLower()).toBe(true);
    expect(component.hasDigit()).toBe(true);
    expect(component.hasSymbol()).toBe(true);
    expect(component.passwordsMatch()).toBe(true);
    expect(component.isFormValid()).toBe(true);

    const submitBtn: HTMLButtonElement = fixture.nativeElement.querySelector('button[type="submit"]');
    expect(submitBtn.disabled).toBe(false);
  });

  it('muestra detalles cuando el backend responde invalid_input con details', () => {
    authServiceMock.changePassword.mockReturnValue(
      throwError(() => ({
        code: 'invalid_input',
        status: 400,
        details: { rule: 'la contraseña debe tener al menos 12 caracteres' }
      }))
    );

    component.currentPassword = 'ClaveActual2026!';
    component.newPassword = 'NuevaClaveValida2026!';
    component.confirmPassword = 'NuevaClaveValida2026!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toContain('la contraseña debe tener al menos 12 caracteres');
    const banner = fixture.nativeElement.querySelector('.error-banner');
    expect(banner?.textContent).toContain('la contraseña debe tener al menos 12 caracteres');
  });

  it('muestra mensaje explícito del backend cuando la contraseña actual es incorrecta', () => {
    authServiceMock.changePassword.mockReturnValue(
      throwError(() => ({
        code: 'invalid_input',
        status: 400,
        message: 'la contraseña actual es incorrecta'
      }))
    );

    component.currentPassword = 'ClaveErronea2026!';
    component.newPassword = 'NuevaClaveValida2026!';
    component.confirmPassword = 'NuevaClaveValida2026!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('La contraseña actual es incorrecta');
  });

  it('muestra mensaje de sesión expirada en error 401 unauthenticated', () => {
    authServiceMock.changePassword.mockReturnValue(
      throwError(() => ({ code: 'unauthenticated', status: 401 }))
    );

    component.currentPassword = 'ClaveActual2026!';
    component.newPassword = 'NuevaClaveValida2026!';
    component.confirmPassword = 'NuevaClaveValida2026!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('Sesión no válida o expirada. Por favor, inicia sesión nuevamente.');
  });

  it('muestra mensaje de usuario inactivo cuando el usuario fue dado de baja', () => {
    authServiceMock.changePassword.mockReturnValue(
      throwError(() => ({ code: 'user_inactive' }))
    );

    component.currentPassword = 'ClaveActual2026!';
    component.newPassword = 'NuevaClaveValida2026!';
    component.confirmPassword = 'NuevaClaveValida2026!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('El usuario se encuentra inactivo. Contacta al administrador.');
  });

  it('muestra mensaje de error de conexión en falla de red', () => {
    authServiceMock.changePassword.mockReturnValue(
      throwError(() => ({ code: 'network_error', status: 0 }))
    );

    component.currentPassword = 'ClaveActual2026!';
    component.newPassword = 'NuevaClaveValida2026!';
    component.confirmPassword = 'NuevaClaveValida2026!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('No se pudo conectar con el servidor. Verifica tu conexión a internet.');
  });
});
