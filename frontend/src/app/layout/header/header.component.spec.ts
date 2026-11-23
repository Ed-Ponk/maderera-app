import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { HeaderComponent } from './header.component';
import { HealthService } from '../../core/http/health.service';
import { AuthStore } from '../../core/state/auth.store';
import { AuthService } from '../../core/services/auth.service';
import { AlertsStore } from '../../core/state/alerts.store';
import { AlertsService } from '../../core/services/alerts.service';

describe('HeaderComponent', () => {
  let component: HeaderComponent;
  let fixture: ComponentFixture<HeaderComponent>;
  let authStore: AuthStore;
  let alertsStore: AlertsStore;
  let authServiceMock: { logout: jest.Mock };
  let alertsServiceMock: { getUnreadCount: jest.Mock; listAlerts: jest.Mock; resolveAlert: jest.Mock };

  beforeEach(() => {
    authServiceMock = {
      logout: jest.fn().mockReturnValue(of({}))
    };

    alertsServiceMock = {
      getUnreadCount: jest.fn().mockReturnValue(of({ unread_count: 4 })),
      listAlerts: jest.fn().mockReturnValue(of({ alerts: [], total: 0 })),
      resolveAlert: jest.fn().mockReturnValue(of({ message: 'ok' }))
    };

    TestBed.configureTestingModule({
      imports: [HeaderComponent],
      providers: [
        AuthStore,
        AlertsStore,
        provideRouter([]),
        {
          provide: HealthService,
          useValue: { health: () => ({ status: 'ok' }) }
        },
        { provide: AuthService, useValue: authServiceMock },
        { provide: AlertsService, useValue: alertsServiceMock }
      ]
    });

    authStore = TestBed.inject(AuthStore);
    alertsStore = TestBed.inject(AlertsStore);

    authStore.setSession('fake-token', {
      id: 'u1',
      email: 'owner@test.com',
      fullName: 'Owner Test',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });

    authStore.setWarehouses([
      {
        id: 'wh-1',
        code: 'PAITA',
        name: 'Sede Paita',
        address: 'Paita',
        is_main: true,
        is_active: true
      }
    ]);

    fixture = TestBed.createComponent(HeaderComponent);
    component = fixture.componentInstance;

    fixture.detectChanges();
  });

  it('debe crearse y mostrar la campana con el badge de no leídas', () => {
    expect(component).toBeTruthy();
    expect(alertsServiceMock.getUnreadCount).toHaveBeenCalled();
    expect(alertsStore.unreadCount()).toBe(4);

    const compiled = fixture.nativeElement as HTMLElement;
    const badge = compiled.querySelector('.unread-badge');
    expect(badge?.textContent?.trim()).toBe('4');
  });

  it('permite cerrar sesión', () => {
    component.onLogout();
    expect(authServiceMock.logout).toHaveBeenCalled();
  });
});
