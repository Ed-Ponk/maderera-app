import { getAuthErrorMessage, extractWaitTime, formatErrorDetails } from './auth-error-mapper';

describe('auth-error-mapper', () => {
  describe('formatErrorDetails', () => {
    it('devuelve cadena vacía si no hay detalles', () => {
      expect(formatErrorDetails(null)).toBe('');
      expect(formatErrorDetails(undefined)).toBe('');
      expect(formatErrorDetails({})).toBe('');
    });

    it('formatea strings o arrays de detalles', () => {
      expect(formatErrorDetails('Error de regla')).toBe('Error de regla');
      expect(formatErrorDetails(['regla 1', 'regla 2'])).toBe('regla 1. regla 2');
    });

    it('formatea mapas clave-valor', () => {
      const formatted = formatErrorDetails({ password: 'muy corta', email: 'invalido' });
      expect(formatted).toContain('muy corta');
      expect(formatted).toContain('invalido');
    });
  });

  describe('extractWaitTime', () => {
    it('extrae segundos numéricos y los convierte a minutos si es múltiplo de 60', () => {
      expect(extractWaitTime({ retry_after: 900 })).toBe('15 minutos');
      expect(extractWaitTime({ retry_after_seconds: 60 })).toBe('1 minuto');
      expect(extractWaitTime({ wait_seconds: 45 })).toBe('45 segundos');
    });

    it('extrae strings de tiempo o minutos explícitos', () => {
      expect(extractWaitTime({ wait_time: '10 minutos' })).toBe('10 minutos');
      expect(extractWaitTime({ minutes: 5 })).toBe('5 minutos');
      expect(extractWaitTime(null, 'Por favor espera 30 segundos')).toBe('30 segundos');
    });

    it('devuelve null si no existe información de tiempo', () => {
      expect(extractWaitTime({})).toBeNull();
      expect(extractWaitTime(null, 'Error general')).toBeNull();
    });
  });

  describe('getAuthErrorMessage en contexto de Login', () => {
    it('unifica credenciales incorrectas (unauthenticated / 401) en "Correo o contraseña incorrectos"', () => {
      const res = getAuthErrorMessage({ code: 'unauthenticated', status: 401 }, 'login');
      expect(res).toBe('Correo o contraseña incorrectos');
    });

    it('unifica usuario inexistente (not_found / 404) en el MISMO "Correo o contraseña incorrectos"', () => {
      const res = getAuthErrorMessage({ code: 'not_found', status: 404 }, 'login');
      expect(res).toBe('Correo o contraseña incorrectos');
    });

    it('unifica usuario inactivo (user_inactive) en el MISMO "Correo o contraseña incorrectos"', () => {
      const res = getAuthErrorMessage({ code: 'user_inactive' }, 'login');
      expect(res).toBe('Correo o contraseña incorrectos');
    });

    it('maneja too_many_requests sin tiempo de espera', () => {
      const res = getAuthErrorMessage({ code: 'too_many_requests', status: 429 }, 'login');
      expect(res).toBe('Demasiados intentos fallidos. Por favor, espera unos momentos antes de reintentar.');
    });

    it('maneja too_many_requests con tiempo de espera en details', () => {
      const res = getAuthErrorMessage(
        { code: 'too_many_requests', status: 429, details: { retry_after: 900 } },
        'login'
      );
      expect(res).toBe('Demasiados intentos fallidos. Intenta nuevamente en 15 minutos.');
    });

    it('maneja red caída (network_error o status 0)', () => {
      const res0 = getAuthErrorMessage({ status: 0 }, 'login');
      expect(res0).toBe('No se pudo conectar con el servidor. Verifica tu conexión a internet.');

      const resNet = getAuthErrorMessage({ code: 'network_error' }, 'login');
      expect(resNet).toBe('No se pudo conectar con el servidor. Verifica tu conexión a internet.');
    });

    it('maneja error 5xx (internal_error, 500, database_error)', () => {
      const res500 = getAuthErrorMessage({ status: 500 }, 'login');
      expect(res500).toBe('Ocurrió un error interno en el servidor. Intenta nuevamente más tarde.');

      const resDb = getAuthErrorMessage({ code: 'database_error' }, 'login');
      expect(resDb).toBe('Ocurrió un error interno en el servidor. Intenta nuevamente más tarde.');
    });
  });

  describe('getAuthErrorMessage en contexto de Cambio de Clave / General', () => {
    it('muestra detalles cuando invalid_input incluye details', () => {
      const res = getAuthErrorMessage(
        {
          code: 'invalid_input',
          status: 400,
          details: { rule: 'la contraseña debe tener al menos 12 caracteres' }
        },
        'change-password'
      );
      expect(res).toContain('la contraseña debe tener al menos 12 caracteres');
    });

    it('muestra el mensaje explícito del backend cuando invalid_input no tiene details', () => {
      const res = getAuthErrorMessage(
        {
          code: 'invalid_input',
          status: 400,
          message: 'la contraseña actual es incorrecta'
        },
        'change-password'
      );
      expect(res).toBe('La contraseña actual es incorrecta');
    });

    it('muestra mensaje amigable en unauthenticated fuera de login', () => {
      const res = getAuthErrorMessage({ code: 'unauthenticated', status: 401 }, 'change-password');
      expect(res).toBe('Sesión no válida o expirada. Por favor, inicia sesión nuevamente.');
    });

    it('muestra mensaje para user_inactive fuera de login', () => {
      const res = getAuthErrorMessage({ code: 'user_inactive' }, 'change-password');
      expect(res).toBe('El usuario se encuentra inactivo. Contacta al administrador.');
    });

    it('muestra mensaje para password_change_required', () => {
      const res = getAuthErrorMessage({ code: 'password_change_required' });
      expect(res).toBe('Debes cambiar tu contraseña antes de continuar.');
    });
  });
});
