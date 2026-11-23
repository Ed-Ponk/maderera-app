import { Injectable, inject, signal } from '@angular/core';
import { AlertsService } from '../services/alerts.service';
import { AuthStore } from './auth.store';
import { Alert, AlertSeverity, AlertType } from '../models/alerts.models';

@Injectable({
  providedIn: 'root'
})
export class AlertsStore {
  private readonly alertsService = inject(AlertsService);
  readonly authStore = inject(AuthStore);

  // Conteo no leído para campana
  readonly unreadCount = signal<number>(0);

  // Lista de alertas en bandeja
  readonly alerts = signal<Alert[]>([]);
  readonly total = signal<number>(0);
  readonly status = signal<'idle' | 'loading' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);

  // Filtros activos
  readonly filterSeverity = signal<string>('');
  readonly filterAlertType = signal<string>('');
  readonly unresolvedOnly = signal<boolean>(true);

  // Resolución de alerta
  readonly resolvingAlertId = signal<string | null>(null);

  loadUnreadCount(): void {
    const wh = this.authStore.activeWarehouse();
    // Administrativo pasa warehouse_id; Dueño puede ver de su sede activa si la tiene
    const whId = wh?.id;

    this.alertsService.getUnreadCount(whId).subscribe({
      next: (res) => {
        this.unreadCount.set(res.unread_count ?? 0);
      },
      error: () => {
        // En caso de error de red o no autorizado no rompe la UI
      }
    });
  }

  loadAlerts(): void {
    this.status.set('loading');
    this.errorMessage.set(null);

    const wh = this.authStore.activeWarehouse();
    const whId = wh?.id;

    this.alertsService.listAlerts({
      warehouseId: whId,
      severity: this.filterSeverity() || undefined,
      alertType: this.filterAlertType() || undefined,
      unresolvedOnly: this.unresolvedOnly(),
      limit: 100,
      offset: 0
    }).subscribe({
      next: (res) => {
        this.alerts.set(res.alerts ?? []);
        this.total.set(res.total ?? 0);
        this.status.set('success');
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error cargando lista de alertas.');
      }
    });
  }

  resolveAlert(alertId: string, onSuccess?: () => void): void {
    this.resolvingAlertId.set(alertId);

    this.alertsService.resolveAlert(alertId).subscribe({
      next: () => {
        this.resolvingAlertId.set(null);
        // Actualizar la alerta localmente
        const now = new Date().toISOString();
        if (this.unresolvedOnly()) {
          this.alerts.set(this.alerts().filter((a) => a.id !== alertId));
          this.total.set(Math.max(0, this.total() - 1));
        } else {
          this.alerts.set(this.alerts().map((a) => a.id === alertId ? { ...a, resolved_at: now } : a));
        }
        // Disminuir unreadCount
        this.unreadCount.set(Math.max(0, this.unreadCount() - 1));
        if (onSuccess) onSuccess();
      },
      error: (err) => {
        this.resolvingAlertId.set(null);
        this.errorMessage.set(err?.error?.error?.message ?? 'Error al resolver alerta.');
      }
    });
  }

  setFilterSeverity(sev: string): void {
    this.filterSeverity.set(sev);
    this.loadAlerts();
  }

  setFilterAlertType(type: string): void {
    this.filterAlertType.set(type);
    this.loadAlerts();
  }

  setUnresolvedOnly(val: boolean): void {
    this.unresolvedOnly.set(val);
    this.loadAlerts();
  }
}
