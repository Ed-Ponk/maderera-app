import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import { Alert, ListAlertsResponse, UnreadCountResponse } from '../models/alerts.models';

export interface ListAlertsFilters {
  warehouseId?: string;
  severity?: string;
  alertType?: string;
  unresolvedOnly?: boolean;
  limit?: number;
  offset?: number;
}

@Injectable({
  providedIn: 'root'
})
export class AlertsService {
  private readonly http = inject(HttpClient);

  getUnreadCount(warehouseId?: string): Observable<UnreadCountResponse> {
    let params = new HttpParams();
    if (warehouseId) {
      params = params.set('warehouse_id', warehouseId);
    }
    return this.http.get<UnreadCountResponse>('/api/v1/notifications/alerts/unread-count', { params });
  }

  listAlerts(filters: ListAlertsFilters = {}): Observable<ListAlertsResponse> {
    let params = new HttpParams();
    if (filters.warehouseId) {
      params = params.set('warehouse_id', filters.warehouseId);
    }
    if (filters.severity) {
      params = params.set('severity', filters.severity);
    }
    if (filters.alertType) {
      params = params.set('alert_type', filters.alertType);
    }
    if (filters.unresolvedOnly !== undefined) {
      params = params.set('unresolved_only', filters.unresolvedOnly ? 'true' : 'false');
    }
    if (filters.limit !== undefined && filters.limit > 0) {
      params = params.set('limit', filters.limit.toString());
    }
    if (filters.offset !== undefined && filters.offset >= 0) {
      params = params.set('offset', filters.offset.toString());
    }

    return this.http.get<ListAlertsResponse>('/api/v1/notifications/alerts', { params });
  }

  resolveAlert(alertId: string): Observable<{ message: string }> {
    return this.http.post<{ message: string }>(`/api/v1/notifications/alerts/${alertId}/resolve`, {});
  }
}
