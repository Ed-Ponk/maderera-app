import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { AlertsStore } from './alerts.store';
import { AlertsService } from '../services/alerts.service';
import { AuthStore } from './auth.store';
import { Alert } from '../models/alerts.models';

describe('AlertsStore', () => {
  let store: AlertsStore;
  let alertsServiceMock: Mocked<Partial<AlertsService>>;
  let authStore: AuthStore;

  const mockAlert: Alert = {
    id: 'alt-1',
    alert_type: 'stock_minimo',
    severity: 'warning',
    payload: {
      product_name: 'Pino Oregón 2x4',
      current_balance: 5,
      min_stock: 10
    },
    created_at: '2026-11-20T10:00:00Z',
    updated_at: '2026-11-20T10:00:00Z'
  };

  beforeEach(() => {
    alertsServiceMock = {
      getUnreadCount: vi.fn().mockReturnValue(of({ unread_count: 3 })),
      listAlerts: vi.fn().mockReturnValue(of({ alerts: [mockAlert], total: 1 })),
      resolveAlert: vi.fn().mockReturnValue(of({ message: 'Alerta resuelta' }))
    };

    TestBed.configureTestingModule({
      providers: [
        AlertsStore,
        AuthStore,
        { provide: AlertsService, useValue: alertsServiceMock }
      ]
    });

    store = TestBed.inject(AlertsStore);
    authStore = TestBed.inject(AuthStore);

    authStore.setActiveWarehouse({
      id: 'wh-1',
      code: 'PAITA',
      name: 'Sede Paita',
      address: 'Paita',
      is_main: true,
      is_active: true
    });
  });

  it('loadUnreadCount actualiza el conteo de no leídas', () => {
    store.loadUnreadCount();
    expect(alertsServiceMock.getUnreadCount).toHaveBeenCalledWith('wh-1');
    expect(store.unreadCount()).toBe(3);
  });

  it('loadAlerts carga la lista y total de alertas', () => {
    store.loadAlerts();
    expect(alertsServiceMock.listAlerts).toHaveBeenCalledWith({
      warehouseId: 'wh-1',
      severity: undefined,
      alertType: undefined,
      unresolvedOnly: true,
      limit: 100,
      offset: 0
    });
    expect(store.alerts().length).toBe(1);
    expect(store.total()).toBe(1);
    expect(store.status()).toBe('success');
  });

  it('resolveAlert resuelve la alerta y decrementa unreadCount y la remueve de no resueltas', () => {
    store.loadUnreadCount();
    store.loadAlerts();
    expect(store.alerts().length).toBe(1);
    expect(store.unreadCount()).toBe(3);

    store.resolveAlert('alt-1');
    expect(alertsServiceMock.resolveAlert).toHaveBeenCalledWith('alt-1');
    expect(store.alerts().length).toBe(0);
    expect(store.unreadCount()).toBe(2);
  });

  it('cambio de filtros recarga las alertas', () => {
    store.setFilterSeverity('critical');
    expect(alertsServiceMock.listAlerts).toHaveBeenCalledWith(
      expect.objectContaining({ severity: 'critical' })
    );

    store.setFilterAlertType('stock_negativo');
    expect(alertsServiceMock.listAlerts).toHaveBeenCalledWith(
      expect.objectContaining({ alertType: 'stock_negativo' })
    );
  });
});
