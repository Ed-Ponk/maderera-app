import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Router } from '@angular/router';
import { Observable, catchError, map, of, switchMap, tap } from 'rxjs';
import { AuthStore } from '../state/auth.store';
import { AuthBroadcastService } from './auth.broadcast';
import { LoginResponse, RefreshResponse } from '../models/auth.models';
import { Warehouse } from '../models/warehouse.models';

type SessionResponse = LoginResponse | RefreshResponse;

@Injectable({
  providedIn: 'root'
})
export class AuthService {
  private readonly http = inject(HttpClient);
  private readonly router = inject(Router);
  private readonly store = inject(AuthStore);
  private readonly broadcast = inject(AuthBroadcastService);

  constructor() {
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
      tap((res) => this.applySession(res)),
      switchMap((res) => this.loadMyWarehouses().pipe(map(() => res))),
      tap((res) => {
        if (res.user.must_change_password) {
          this.router.navigate(['/cambiar-clave']);
        } else {
          this.router.navigate(['/']);
        }
      })
    );
  }

  refreshToken(): Observable<RefreshResponse> {
    return this.http.post<RefreshResponse>(
      '/api/v1/auth/refresh',
      {},
      { withCredentials: true }
    ).pipe(
      tap((res) => this.applySession(res))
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

  revokeSession(): void {
    this.store.clearSession();
    this.broadcast.notifySessionRevoked();
    this.router.navigate(['/login']);
  }

  changePassword(currentPassword: string, newPassword: string): Observable<LoginResponse> {
    return this.http.post<LoginResponse>(
      '/api/v1/auth/change-password',
      { current_password: currentPassword, new_password: newPassword },
      { withCredentials: true }
    ).pipe(
      tap((res) => this.applySession(res)),
      switchMap((res) => this.loadMyWarehouses(true).pipe(map(() => res))),
      tap(() => this.router.navigate(['/']))
    );
  }

  loadMyWarehouses(strict = false): Observable<Warehouse[]> {
    const request$ = this.http.get<Warehouse[]>('/api/v1/warehouses/my-warehouses').pipe(
      tap((warehouses) => {
        this.store.setWarehouses(warehouses);
      })
    );

    return strict ? request$ : request$.pipe(catchError(() => of([])));
  }

  private applySession(res: SessionResponse): void {
    if (!res?.access_token || !res?.user) {
      throw new Error('Respuesta de sesión inválida: falta access_token o user');
    }

    this.store.setSession(res.access_token, {
      id: res.user.id,
      email: res.user.email,
      fullName: res.user.full_name,
      role: res.user.role,
      mustChangePassword: res.user.must_change_password,
      warehouses: res.user.warehouses ?? []
    });
  }
}
