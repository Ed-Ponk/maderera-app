export type AlertSeverity = 'info' | 'warning' | 'critical';

export type AlertType =
  | 'stock_minimo'
  | 'stock_negativo'
  | 'diferencia_transferencia'
  | 'conciliacion'
  | string;

export interface Alert {
  id: string;
  alert_type: AlertType;
  dedup_key?: string;
  severity: AlertSeverity;
  payload: Record<string, any>;
  resolved_at?: string;
  resolved_by?: string;
  created_at: string;
  updated_at: string;
}

export interface ListAlertsResponse {
  alerts: Alert[];
  total: number;
}

export interface UnreadCountResponse {
  unread_count: number;
}
