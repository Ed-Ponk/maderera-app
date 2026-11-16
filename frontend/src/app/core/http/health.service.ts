import { Injectable, inject, signal } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable, tap } from 'rxjs';

export interface SystemHealth {
  status: 'ok' | 'degraded';
  database: 'ok' | 'error';
  checkedAt?: Date;
  latencyMs?: number;
}

export interface HealthDetails {
  status: string;
  database: {
    status: string;
    latency_ms: number;
  };
  uptime_seconds: number;
}

@Injectable({
  providedIn: 'root'
})
export class HealthService {
  private readonly http = inject(HttpClient);

  readonly health = signal<SystemHealth | null>(null);
  readonly details = signal<HealthDetails | null>(null);
  readonly loading = signal<boolean>(false);
  readonly error = signal<string | null>(null);

  checkHealth(): Observable<SystemHealth> {
    this.loading.set(true);
    this.error.set(null);
    const start = performance.now();

    return this.http.get<SystemHealth>('/api/v1/health').pipe(
      tap({
        next: (res) => {
          const latency = Math.round(performance.now() - start);
          const fullHealth: SystemHealth = {
            ...res,
            checkedAt: new Date(),
            latencyMs: latency
          };
          this.health.set(fullHealth);
          this.loading.set(false);
        },
        error: (err) => {
          const latency = Math.round(performance.now() - start);
          this.health.set({
            status: 'degraded',
            database: 'error',
            checkedAt: new Date(),
            latencyMs: latency
          });
          this.error.set(err.message || 'Error consultando salud del sistema');
          this.loading.set(false);
        }
      })
    );
  }

  checkHealthDetails(): Observable<HealthDetails> {
    return this.http.get<HealthDetails>('/api/v1/health/details').pipe(
      tap({
        next: (res) => this.details.set(res),
        error: () => this.details.set(null)
      })
    );
  }
}
