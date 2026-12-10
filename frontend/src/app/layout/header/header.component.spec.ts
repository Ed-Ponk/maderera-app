import type { Mock } from 'vitest';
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
  let authServiceMock: { logout: Mock };
  let alertsServiceMock: { getUnreadCount: Mock; listAlerts: Mock; resolveAlert: Mock };

  beforeEach(() => {
    authServiceMock = {
      logout: vi.fn().mockReturnValue(of({}))
    };

    alertsServiceMock = {
      getUnreadCount: vi.fn().mockReturnValue(of({ unread_count: 4 })),
      listAlerts: vi.fn().mockReturnValue(of({ alerts: [], total: 0 })),
      resolveAlert: vi.fn().mockReturnValue(of({ message: 'ok' }))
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
      },
      {
        id: 'wh-2',
        code: 'CHICLAYO',
        name: 'Sede Chiclayo',
        address: 'Chiclayo',
        is_main: false,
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

  it('selector de sede muestra las sedes disponibles del usuario y actualiza activeWarehouse al cambiar', () => {
    const compiled = fixture.nativeElement as HTMLElement;
    const select = compiled.querySelector('#wh-select') as HTMLSelectElement;
    expect(select).toBeTruthy();
    expect(select.options.length).toBe(2);
    expect(authStore.activeWarehouse()?.id).toBe('wh-1');

    select.value = 'wh-2';
    select.dispatchEvent(new Event('change'));
    fixture.detectChanges();

    expect(authStore.activeWarehouse()?.id).toBe('wh-2');
  });

  it('permite cerrar sesión', () => {
    component.onLogout();
    expect(authServiceMock.logout).toHaveBeenCalled();
  });
});
