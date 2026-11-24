import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Router } from '@angular/router';
import { Observable, tap, switchMap, of, catchError } from 'rxjs';
import { AuthStore } from '../state/auth.store';
import { AuthBroadcastService } from './auth.broadcast';
import { LoginResponse, RefreshResponse } from '../models/auth.models';
import { Warehouse } from '../models/warehouse.models';

@Injectable({
  providedIn: 'root'
})
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly router = inject(Router);
  private readonly store = inject(AuthStore);
  private readonly broadcast = inject(AuthBroadcastService);

  constructor() {
    // Escuchar eventos de otras pestañas para cerrar sesión inmediatamente
    this.broadcast.onEvent().subscribe((event) => {
      if (event.type === 'LOGOUT' || event.type === 'SESSION_REVOKED') {
        this.store.clearSession();
        this.router.navigate(['/login']);
      }
    });
  }

  login(email: string, password: string): Observable<LoginResponse> {
    return this.http.post<LoginResponse>(
      '/api/v1/auth/login',
      { email, password },
      { withCredentials: true }
    ).pipe(
      tap((res) => {
        this.store.setSession(res.access_token, {
          id: res.user.id,
          email: res.user.email,
          fullName: res.user.full_name,
          role: res.user.role,
          mustChangePassword: res.user.must_change_password,
          warehouses: res.user.warehouses
        });
      }),
      switchMap((res) => {
        // Cargar sedes activas para el selector
        return this.loadMyWarehouses().pipe(
          tap(() => {
            if (res.user.must_change_password) {
              this.router.navigate(['/cambiar-clave']);
            } else {
              this.router.navigate(['/']);
            }
          }),
          switchMap(() => of(res))
        );
      })
    );
  }

  refreshToken(): Observable<RefreshResponse> {
    return this.http.post<RefreshResponse>(
      '/api/v1/auth/refresh',
      {},
      { withCredentials: true }
    ).pipe(
      tap((res) => {
        this.store.setSession(res.access_token, {
          id: res.user.id,
          email: res.user.email,
          fullName: res.user.full_name,
          role: res.user.role,
          mustChangePassword: res.user.must_change_password,
          warehouses: res.user.warehouses
        });
      })
    );
  }

  logout(): Observable<void> {
    return this.http.post<void>(
      '/api/v1/auth/logout',
      {},
      { withCredentials: true }
    ).pipe(
      catchError(() => of(undefined)),
      tap(() => {
        this.store.clearSession();
        this.broadcast.notifyLogout();
        this.router.navigate(['/login']);
      })
    );
  }

  changePassword(currentPassword: string, newPassword: string): Observable<{ status: string }> {
    return this.http.post<{ status: string }>(
      '/api/v1/auth/change-password',
      { current_password: currentPassword, new_password: newPassword }
    ).pipe(
      tap(() => {
        const u = this.store.user();
        if (u) {
          this.store.setSession(this.store.accessToken()!, {
            ...u,
            mustChangePassword: false
          });
        }
        this.router.navigate(['/']);
      })
    );
  }

  loadMyWarehouses(): Observable<Warehouse[]> {
    return this.http.get<Warehouse[]>('/api/v1/warehouses/my-warehouses').pipe(
      tap((warehouses) => {
        this.store.setWarehouses(warehouses);
      }),
      catchError(() => of([]))
    );
  }
}
