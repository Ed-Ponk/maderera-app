import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { AlertsPageComponent } from './alerts-page.component';
import { AlertsStore } from '../../../core/state/alerts.store';
import { AlertsService } from '../../../core/services/alerts.service';
import { AuthStore } from '../../../core/state/auth.store';
import { Alert } from '../../../core/models/alerts.models';

describe('AlertsPageComponent', () => {
  let component: AlertsPageComponent;
  let fixture: ComponentFixture<AlertsPageComponent>;
  let alertsStore: AlertsStore;
  let alertsServiceMock: { getUnreadCount: Mock; listAlerts: Mock; resolveAlert: Mock };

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
      getUnreadCount: vi.fn().mockReturnValue(of({ unread_count: 1 })),
      listAlerts: vi.fn().mockReturnValue(of({ alerts: [mockAlert], total: 1 })),
      resolveAlert: vi.fn().mockReturnValue(of({ message: 'ok' }))
    };

    TestBed.configureTestingModule({
      imports: [AlertsPageComponent],
      providers: [
        AlertsStore,
        AuthStore,
        provideRouter([]),
        { provide: AlertsService, useValue: alertsServiceMock }
      ]
    });

    fixture = TestBed.createComponent(AlertsPageComponent);
    component = fixture.componentInstance;
    alertsStore = TestBed.inject(AlertsStore);

    fixture.detectChanges();
  });

  it('debe crearse y consultar la lista y el conteo de no leídas', () => {
    expect(component).toBeTruthy();
    expect(alertsServiceMock.listAlerts).toHaveBeenCalled();
    expect(alertsServiceMock.getUnreadCount).toHaveBeenCalled();
    expect(alertsStore.alerts().length).toBe(1);
  });

  it('permite resolver una alerta', () => {
    component.resolveAlert('alt-1');
    expect(alertsServiceMock.resolveAlert).toHaveBeenCalledWith('alt-1');
  });
});
