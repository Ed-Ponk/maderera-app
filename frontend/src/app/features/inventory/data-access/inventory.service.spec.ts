import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { InventoryService } from './inventory.service';
import { RegisterIngressRequest, RegisterExitRequest } from './inventory.models';

describe('InventoryService', () => {
  let service: InventoryService;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        InventoryService,
        provideHttpClient(),
        provideHttpClientTesting()
      ]
    });

    service = TestBed.inject(InventoryService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('getStock envía petición GET con warehouse_id', () => {
    service.getStock('wh-1').subscribe();

    const req = httpMock.expectOne('/api/v1/inventory/stock?warehouse_id=wh-1');
    expect(req.request.method).toBe('GET');
    req.flush([]);
  });

  it('registerIngress envía POST con cabecera Idempotency-Key', () => {
    const payload: RegisterIngressRequest = {
      warehouse_id: 'wh-1',
      reason_code: 'compra_aserradero',
      lines: [{ variant_id: 'v1', quantity: 10 }]
    };

    service.registerIngress(payload, 'idemp-123').subscribe();

    const req = httpMock.expectOne('/api/v1/inventory/ingress');
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Idempotency-Key')).toBe('idemp-123');
    expect(req.request.body).toEqual(payload);
    req.flush({ document_id: 'doc-1', warehouse_id: 'wh-1', status: 'completed', created_at: '2026-11-19T10:00:00Z' });
  });

  it('registerExit envía POST con cabecera Idempotency-Key', () => {
    const payload: RegisterExitRequest = {
      warehouse_id: 'wh-1',
      reason_code: 'venta_mostrador',
      lines: [{ variant_id: 'v1', quantity: 5 }]
    };

    service.registerExit(payload, 'idemp-exit-1').subscribe();

    const req = httpMock.expectOne('/api/v1/inventory/exit');
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Idempotency-Key')).toBe('idemp-exit-1');
    req.flush({ document_id: 'doc-exit', warehouse_id: 'wh-1', status: 'completed', created_at: '2026-11-19T10:00:00Z' });
  });

  it('completeLineCost envía POST a la ruta con id de línea', () => {
    service.completeLineCost('line-456', '15.5000', 'idemp-cost-1').subscribe();

    const req = httpMock.expectOne('/api/v1/inventory/movement-lines/line-456/cost');
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Idempotency-Key')).toBe('idemp-cost-1');
    expect(req.request.body).toEqual({ unit_cost: '15.5000' });
    req.flush({ line_id: 'line-456', unit_cost: '15.5000', created_at: '2026-11-19T10:00:00Z' });
  });
});
