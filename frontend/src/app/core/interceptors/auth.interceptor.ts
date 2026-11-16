import { HttpInterceptorFn, HttpRequest, HttpHandlerFn, HttpEvent, HttpErrorResponse } from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { Observable, BehaviorSubject, throwError } from 'rxjs';
import { catchError, filter, switchMap, take } from 'rxjs/operators';
import { AuthStore } from '../state/auth.store';
import { AuthService } from '../services/auth.service';
import { AuthBroadcastService } from '../services/auth.broadcast';

let isRefreshing = false;
const refreshTokenSubject = new BehaviorSubject<string | null>(null);

export const authInterceptor: HttpInterceptorFn = (req: HttpRequest<unknown>, next: HttpHandlerFn): Observable<HttpEvent<unknown>> => {
  const store = inject(AuthStore);
  const authService = inject(AuthService);
  const broadcast = inject(AuthBroadcastService);
  const router = inject(Router);

  // 1. Adjuntar Bearer Token y X-Warehouse-Id a peticiones dirigidas a la API
  let modifiedReq = req;
  const token = store.accessToken();
  const activeWarehouse = store.activeWarehouse();

  const headers: Record<string, string> = {};
  if (token && !req.headers.has('Authorization')) {
    headers['Authorization'] = `Bearer ${token}`;
  }
  if (activeWarehouse && !req.headers.has('X-Warehouse-Id')) {
    headers['X-Warehouse-Id'] = activeWarehouse.id;
  }

  if (Object.keys(headers).length > 0) {
    modifiedReq = req.clone({
      setHeaders: headers
    });
  }

  return next(modifiedReq).pipe(
    catchError((error: unknown) => {
      if (error instanceof HttpErrorResponse && error.status === 401) {
        // Regla de no-reintento infinito: si el error proviene de /refresh o /login, abortar de inmediato
        if (req.url.includes('/api/v1/auth/refresh') || req.url.includes('/api/v1/auth/login')) {
          store.clearSession();
          router.navigate(['/login']);
          return throwError(() => error);
        }

        // Si ya hay un reintento marcado en el request, no entrar en bucle
        if (req.headers.has('X-Refresh-Retry')) {
          store.clearSession();
          router.navigate(['/login']);
          return throwError(() => error);
        }

        // Single-Flight: Si no hay un refresh en curso, iniciarlo
        if (!isRefreshing) {
          isRefreshing = true;
          refreshTokenSubject.next(null);

          return authService.refreshToken().pipe(
            switchMap((refreshRes) => {
              isRefreshing = false;
              refreshTokenSubject.next(refreshRes.access_token);

              // Reintentar la petición original con el nuevo token y marca de un solo reintento
              const retriedReq = req.clone({
                setHeaders: {
                  Authorization: `Bearer ${refreshRes.access_token}`,
                  'X-Refresh-Retry': '1'
                }
              });
              return next(retriedReq);
            }),
            catchError((refreshErr) => {
              isRefreshing = false;
              refreshTokenSubject.next(null);
              store.clearSession();
              broadcast.notifySessionRevoked();
              router.navigate(['/login']);
              return throwError(() => refreshErr);
            })
          );
        } else {
          // Peticiones concurrentes en vuelo: esperan a que el refresh en curso emita el nuevo token
          return refreshTokenSubject.pipe(
            filter((newToken): newToken is string => newToken !== null),
            take(1),
            switchMap((newToken) => {
              const retriedReq = req.clone({
                setHeaders: {
                  Authorization: `Bearer ${newToken}`,
                  'X-Refresh-Retry': '1'
                }
              });
              return next(retriedReq);
            }),
            catchError((waitErr) => {
              store.clearSession();
              router.navigate(['/login']);
              return throwError(() => waitErr);
            })
          );
        }
      }

      return throwError(() => error);
    })
  );
};
