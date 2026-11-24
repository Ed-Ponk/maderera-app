export type AuthContext = 'login' | 'change-password' | 'default';

export interface RawAuthError {
  code?: string;
  message?: string;
  status?: number;
  details?: Record<string, unknown> | null;
  error?: {
    code?: string;
    message?: string;
    details?: Record<string, unknown> | null;
    error?: {
      code?: string;
      message?: string;
      details?: Record<string, unknown> | null;
    };
  };
}

/**
 * Formatea los detalles de validación de backend si existen.
 */
export function formatErrorDetails(details: unknown): string {
  if (!details) return '';
  if (typeof details === 'string') return details;
  if (Array.isArray(details)) return details.join('. ');
  if (typeof details === 'object') {
    const entries = Object.entries(details as Record<string, unknown>);
    if (entries.length === 0) return '';
    return entries
      .map(([_, val]) => {
        if (Array.isArray(val)) return val.join(', ');
        if (typeof val === 'object' && val !== null) return JSON.stringify(val);
        return `${val}`;
      })
      .join('. ');
  }
  return String(details);
}

/**
 * Extrae tiempo de espera si existe en details o mensaje para too_many_requests.
 */
export function extractWaitTime(details: unknown, message?: string): string | null {
  if (details && typeof details === 'object') {
    const d = details as Record<string, unknown>;
    const raw = d['retry_after'] ?? d['retry_after_seconds'] ?? d['wait_seconds'] ?? d['wait_time'] ?? d['seconds'];
    if (typeof raw === 'number') {
      if (raw >= 60 && raw % 60 === 0) {
        const mins = raw / 60;
        return `${mins} ${mins === 1 ? 'minuto' : 'minutos'}`;
      }
      return `${raw} segundos`;
    }
    if (typeof raw === 'string' && raw.trim().length > 0) {
      return raw.trim();
    }
    if (typeof d['minutes'] === 'number') {
      return `${d['minutes']} ${d['minutes'] === 1 ? 'minuto' : 'minutos'}`;
    }
  }

  if (message) {
    const match = message.match(/(\d+)\s*(segundos|segundo|minutos|minuto|horas|hora|s|m|h)/i);
    if (match) {
      return `${match[1]} ${match[2]}`;
    }
  }

  return null;
}

/**
 * Mapea los códigos y estados del backend a mensajes claros en español.
 * En login, unifica credenciales incorrectas, usuario inexistente e inactivo bajo
 * el mensaje idéntico: "Correo o contraseña incorrectos" para evitar enumeración.
 */
export function getAuthErrorMessage(err: unknown, context: AuthContext = 'default'): string {
  if (!err) {
    return 'Ocurrió un error inesperado. Por favor, reintenta.';
  }

  const errorObj = err as RawAuthError;
  const nested = errorObj.error?.error || errorObj.error || {};
  const code = (nested.code || errorObj.code || '').toLowerCase();
  const status = typeof errorObj.status === 'number' ? errorObj.status : undefined;
  const rawMessage = nested.message || errorObj.message || '';
  const details = nested.details || errorObj.details;

  // 1. Red caída o error de conexión
  if (code === 'network_error' || status === 0) {
    return 'No se pudo conectar con el servidor. Verifica tu conexión a internet.';
  }

  // 2. Contexto de Login: credenciales incorrectas y usuario inexistente o inactivo muestran el mismo mensaje
  if (context === 'login') {
    if (
      code === 'unauthenticated' ||
      code === 'not_found' ||
      code === 'user_inactive' ||
      status === 401 ||
      status === 404
    ) {
      return 'Correo o contraseña incorrectos';
    }
  }

  // 3. Demasiados intentos (too_many_requests / 429) con tiempo de espera si existe
  if (code === 'too_many_requests' || status === 429) {
    const waitTime = extractWaitTime(details, rawMessage);
    if (waitTime) {
      return `Demasiados intentos fallidos. Intenta nuevamente en ${waitTime}.`;
    }
    return 'Demasiados intentos fallidos. Por favor, espera unos momentos antes de reintentar.';
  }

  // 4. Usuario inactivo (fuera del login, ej. sesión invalidada o cambio de clave)
  if (code === 'user_inactive') {
    return 'El usuario se encuentra inactivo. Contacta al administrador.';
  }

  // 5. Cambio de clave obligatorio
  if (code === 'password_change_required') {
    return 'Debes cambiar tu contraseña antes de continuar.';
  }

  // 6. No autenticado / sesión expirada (fuera del login)
  if (code === 'unauthenticated' || status === 401) {
    return 'Sesión no válida o expirada. Por favor, inicia sesión nuevamente.';
  }

  // 7. Entrada inválida con detalles de reglas (invalid_input / 400)
  if (code === 'invalid_input' || status === 400) {
    const formatted = formatErrorDetails(details);
    if (formatted) {
      return formatted;
    }
    if (rawMessage && !rawMessage.toLowerCase().includes('datos proporcionados son inválidos')) {
      return rawMessage.charAt(0).toUpperCase() + rawMessage.slice(1);
    }
    return 'Los datos proporcionados son inválidos o están incompletos.';
  }

  // 8. Errores internos de servidor o base de datos (5xx)
  if (
    (status && status >= 500) ||
    code === 'internal_error' ||
    code === 'database_error' ||
    code === 'service_degraded'
  ) {
    return 'Ocurrió un error interno en el servidor. Intenta nuevamente más tarde.';
  }

  // 9. Mensaje explícito devuelto
  if (rawMessage && typeof rawMessage === 'string' && rawMessage.trim().length > 0) {
    return rawMessage.charAt(0).toUpperCase() + rawMessage.slice(1);
  }

  return 'Ocurrió un error inesperado. Por favor, reintenta.';
}
