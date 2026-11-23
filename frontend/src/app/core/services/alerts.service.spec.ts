import { TestBed } from '@angular/core/testing';
import { HttpClientTestingModule, HttpTestingController } from '@angular/common/http/testing';
import { AlertsService } from './alerts.service';
import { ListAlertsResponse, UnreadCountResponse } from '../models/alerts.models';

describe('AlertsService', () => {
  let service: AlertsService;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [HttpClientTestingModule],
      providers: [AlertsService]
    });
    service = TestBed.inject(AlertsService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('getUnreadCount hace GET con warehouse_id opcional', () => {
    const mockRes: UnreadCountResponse = { unread_count: 5 };

    service.getUnreadCount('wh-1').subscribe((res) => {
      expect(res.unread_count).toBe(5);
    });

    const req = httpMock.expectOne('/api/v1/notifications/alerts/unread-count?warehouse_id=wh-1');
    expect(req.request.method).toBe('GET');
    req.flush(mockRes);
  });

  it('listAlerts mapea correctamente los filtros en query params', () => {
    const mockRes: ListAlertsResponse = { alerts: [], total: 0 };

    service.listAlerts({
      warehouseId: 'wh-1',
      severity: 'critical',
      alertType: 'stock_negativo',
      unresolvedOnly: true,
      limit: 50,
      offset: 0
    }).subscribe((res) => {
      expect(res.total).toBe(0);
    });

    const req = httpMock.expectOne((r) =>
      r.url === '/api/v1/notifications/alerts' &&
      r.params.get('warehouse_id') === 'wh-1' &&
      r.params.get('severity') === 'critical' &&
      r.params.get('alert_type') === 'stock_negativo' &&
      r.params.get('unresolved_only') === 'true' &&
      r.params.get('limit') === '50' &&
      r.params.get('offset') === '0'
    );
    expect(req.request.method).toBe('GET');
    req.flush(mockRes);
  });

  it('resolveAlert hace POST al endpoint correspondiente', () => {
    service.resolveAlert('alert-123').subscribe((res) => {
      expect(res.message).toBe('ok');
    });

    const req = httpMock.expectOne('/api/v1/notifications/alerts/alert-123/resolve');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({});
    req.flush({ message: 'ok' });
  });
});
