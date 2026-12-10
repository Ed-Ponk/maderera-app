import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of, throwError } from 'rxjs';
import { LoginComponent } from './login.component';
import { AuthService } from '../../core/services/auth.service';

describe('LoginComponent - Manejo de Errores y Validación con TestBed', () => {
  let component: LoginComponent;
  let fixture: ComponentFixture<LoginComponent>;
  let authServiceMock: { login: Mock };

  beforeEach(async () => {
    authServiceMock = {
      login: vi.fn().mockReturnValue(of({ access_token: 'fake-token' }))
    };

    await TestBed.configureTestingModule({
      imports: [LoginComponent],
      providers: [
        provideRouter([]),
        { provide: AuthService, useValue: authServiceMock }
      ]
    }).compileComponents();

    fixture = TestBed.createComponent(LoginComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('debe crearse correctamente con botón deshabilitado si faltan credenciales', () => {
    expect(component).toBeTruthy();
    const submitBtn: HTMLButtonElement = fixture.nativeElement.querySelector('button[type="submit"]');
    expect(submitBtn.disabled).toBe(true);
  });

  it('permite alternar visibilidad de contraseña', () => {
    expect(component.showPassword()).toBe(false);
    component.togglePasswordVisibility();
    expect(component.showPassword()).toBe(true);
  });

  it('muestra EL MISMO mensaje "Correo o contraseña incorrectos" en credenciales inválidas (401)', () => {
    authServiceMock.login.mockReturnValue(
      throwError(() => ({ code: 'unauthenticated', status: 401 }))
    );

    component.email = 'usuario@madererasjt.pe';
    component.password = 'ClaveErronea123!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('Correo o contraseña incorrectos');
    const banner = fixture.nativeElement.querySelector('.error-banner');
    expect(banner?.textContent).toContain('Correo o contraseña incorrectos');
  });

  it('muestra EL MISMO mensaje "Correo o contraseña incorrectos" si el usuario no existe (404/not_found)', () => {
    authServiceMock.login.mockReturnValue(
      throwError(() => ({ code: 'not_found', status: 404 }))
    );

    component.email = 'inexistente@madererasjt.pe';
    component.password = 'Cualquiera123!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('Correo o contraseña incorrectos');
  });

  it('muestra EL MISMO mensaje "Correo o contraseña incorrectos" si el usuario está inactivo (no revela estado)', () => {
    authServiceMock.login.mockReturnValue(
      throwError(() => ({ code: 'user_inactive', status: 401 }))
    );

    component.email = 'inactivo@madererasjt.pe';
    component.password = 'ClaveValida123!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('Correo o contraseña incorrectos');
  });

  it('muestra mensaje de bloqueo con tiempo de espera en too_many_requests (429)', () => {
    authServiceMock.login.mockReturnValue(
      throwError(() => ({
        code: 'too_many_requests',
        status: 429,
        details: { retry_after: 900 }
      }))
    );

    component.email = 'dueno@madererasjt.pe';
    component.password = 'IntentoBloqueado1!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('Demasiados intentos fallidos. Intenta nuevamente en 15 minutos.');
  });

  it('muestra mensaje de red caída cuando no hay conexión (status 0)', () => {
    authServiceMock.login.mockReturnValue(
      throwError(() => ({ code: 'network_error', status: 0 }))
    );

    component.email = 'dueno@madererasjt.pe';
    component.password = 'Cualquiera123!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('No se pudo conectar con el servidor. Verifica tu conexión a internet.');
  });

  it('muestra mensaje de error de servidor cuando ocurre error 5xx', () => {
    authServiceMock.login.mockReturnValue(
      throwError(() => ({ code: 'internal_error', status: 500 }))
    );

    component.email = 'dueno@madererasjt.pe';
    component.password = 'Cualquiera123!';
    component.onSubmit();
    fixture.detectChanges();

    expect(component.errorMessage()).toBe('Ocurrió un error interno en el servidor. Intenta nuevamente más tarde.');
  });
});
