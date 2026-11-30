import { HttpContextToken, HttpEvent, HttpHandlerFn, HttpInterceptorFn, HttpRequest } from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { Observable, catchError, finalize, map, of, shareReplay, switchMap, throwError } from 'rxjs';
import { AuthStore } from '../state/auth.store';
import { AuthService } from '../services/auth.service';

export const SKIP_AUTH_REFRESH = new HttpContextToken<boolean>(() => false);

type RefreshResult = { ok: true; token: string } | { ok: false; error: unknown };

let refreshInFlight$: Observable<RefreshResult> | null = null;

function hasStatus(error: unknown, status: number): boolean {
  return typeof error === 'object' && error !== null && 'status' in error && (error as { status?: number }).status === status;
}

function isAuthEndpoint(url: string): boolean {
  return url.includes('/api/v1/auth/refresh') || url.includes('/api/v1/auth/login');
}

export const authInterceptor: HttpInterceptorFn = (req: HttpRequest<unknown>, next: HttpHandlerFn): Observable<HttpEvent<unknown>> => {
  const store = inject(AuthStore);
  const authService = inject(AuthService);
  const router = inject(Router);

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
    modifiedReq = req.clone({ setHeaders: headers });
  }

  let effectiveReq = modifiedReq;

  return next(modifiedReq).pipe(
    catchError((error: unknown) => {
      if (!hasStatus(error, 401)) {
        return throwError(() => error);
      }

      if (effectiveReq.context.get(SKIP_AUTH_REFRESH)) {
        authService.revokeSession();
        return throwError(() => error);
      }

      if (isAuthEndpoint(req.url)) {
        store.clearSession();
        router.navigate(['/login']);
        return throwError(() => error);
      }

      if (!refreshInFlight$) {
        refreshInFlight$ = authService.refreshToken().pipe(
          map((res): RefreshResult => ({ ok: true, token: res.access_token })),
          catchError((refreshError: unknown): Observable<RefreshResult> => {
            if (hasStatus(refreshError, 401)) {
              authService.revokeSession();
            }
            return of({ ok: false, error: refreshError });
          }),
          finalize(() => {
            refreshInFlight$ = null;
          }),
          shareReplay({ bufferSize: 1, refCount: false })
        );
      }

      return refreshInFlight$.pipe(
        switchMap((result) => {
          if (!result.ok) {
            return throwError(() => result.error);
          }

          const retriedReq = effectiveReq.clone({
            setHeaders: { Authorization: `Bearer ${result.token}` },
            context: effectiveReq.context.set(SKIP_AUTH_REFRESH, true)
          });
          effectiveReq = retriedReq;
          return next(retriedReq).pipe(
            catchError((retryError: unknown) => {
              if (hasStatus(retryError, 401)) {
                authService.revokeSession();
              }
              return throwError(() => retryError);
            })
          );
        })
      );
    })
  );
};
