import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { catchError, throwError } from 'rxjs';

export interface ApiError {
  code: string;
  message: string;
  status?: number;
  requestId?: string;
  details?: Record<string, unknown>;
}

function isApiError(error: unknown): error is ApiError {
  return (
    typeof error === 'object' &&
    error !== null &&
    !(error instanceof HttpErrorResponse) &&
    'code' in error &&
    'message' in error
  );
}

export const errorInterceptor: HttpInterceptorFn = (req, next) => {
  return next(req).pipe(
    catchError((error: HttpErrorResponse | ApiError) => {
      if (isApiError(error)) {
        return throwError(() => error);
      }

      let apiError: ApiError = {
        code: 'network_error',
        message: 'No se pudo conectar con el servidor. Verifica tu conexión a internet.',
        status: error.status
      };

      if (error.error && error.error.error) {
        apiError = {
          code: error.error.error.code || 'unknown_error',
          message: error.error.error.message || 'Error en la respuesta del servidor.',
          status: error.status,
          requestId: error.error.error.request_id,
          details: error.error.error.details
        };
      } else if (error.status === 503) {
        apiError = {
          code: 'service_degraded',
          message: 'El servicio o la base de datos se encuentra temporalmente degradado.',
          status: 503
        };
      } else if (error.status >= 500) {
        apiError = {
          code: 'internal_error',
          message: 'Ocurrió un error interno en el servidor. Intenta nuevamente más tarde.',
          status: error.status
        };
      }

      return throwError(() => apiError);
    })
  );
};
