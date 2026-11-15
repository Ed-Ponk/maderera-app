import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { catchError, throwError } from 'rxjs';

export interface ApiError {
  code: string;
  message: string;
  requestId?: string;
  details?: Record<string, unknown>;
}

export const errorInterceptor: HttpInterceptorFn = (req, next) => {
  return next(req).pipe(
    catchError((error: HttpErrorResponse) => {
      let apiError: ApiError = {
        code: 'network_error',
        message: 'No se pudo conectar con el servidor. Verifique su conexion a internet.'
      };

      if (error.error && error.error.error) {
        apiError = {
          code: error.error.error.code || 'unknown_error',
          message: error.error.error.message || 'Error en la respuesta del servidor.',
          requestId: error.error.error.request_id,
          details: error.error.error.details
        };
      } else if (error.status === 503 && error.error) {
        apiError = {
          code: 'service_degraded',
          message: 'El servicio o la base de datos se encuentra temporalmente degradado.'
        };
      }

      return throwError(() => apiError);
    })
  );
};
