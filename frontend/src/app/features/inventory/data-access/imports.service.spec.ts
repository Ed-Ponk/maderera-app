import { TestBed } from '@angular/core/testing';
import { HttpClientTestingModule, HttpTestingController } from '@angular/common/http/testing';
import { ImportsService } from './imports.service';
import { ConfirmImportResult, ValidateImportResult } from './inventory.models';

describe('ImportsService', () => {
  let service: ImportsService;
  let httpMock: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [HttpClientTestingModule],
      providers: [ImportsService]
    });
    service = TestBed.inject(ImportsService);
    httpMock = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('downloadTemplate solicita blob a /api/v1/imports/template', () => {
    const mockBlob = new Blob(['fake-excel'], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });

    service.downloadTemplate().subscribe((blob) => {
      expect(blob).toBeTruthy();
    });

    const req = httpMock.expectOne('/api/v1/imports/template');
    expect(req.request.method).toBe('GET');
    expect(req.request.responseType).toBe('blob');
    req.flush(mockBlob);
  });

  it('uploadBatch envía multipart form a /api/v1/imports/batches', () => {
    const file = new File(['csv content'], 'apertura.csv', { type: 'text/csv' });
    const mockRes: { data: ValidateImportResult } = {
      data: {
        batch_id: 'b-1',
        status: 'vista_previa',
        file_name: 'apertura.csv',
        total_rows: 10,
        valid_rows: 10,
        error_rows: 0
      }
    };

    service.uploadBatch(file, 'wh-1', '2026-11-20').subscribe((res) => {
      expect(res.data.batch_id).toBe('b-1');
    });

    const req = httpMock.expectOne('/api/v1/imports/batches');
    expect(req.request.method).toBe('POST');
    expect(req.request.body instanceof FormData).toBe(true);
    req.flush(mockRes);
  });

  it('confirmBatch envía cabecera Idempotency-Key a /api/v1/imports/batches/:id/confirm', () => {
    const mockRes: { data: ConfirmImportResult } = {
      data: {
        batch_id: 'b-1',
        document_id: 'doc-open-1',
        total_lines: 10,
        created_at: '2026-11-20T10:00:00Z'
      }
    };

    service.confirmBatch('b-1', 'idemp-key-123').subscribe((res) => {
      expect(res.data.document_id).toBe('doc-open-1');
    });

    const req = httpMock.expectOne('/api/v1/imports/batches/b-1/confirm');
    expect(req.request.method).toBe('POST');
    expect(req.request.headers.get('Idempotency-Key')).toBe('idemp-key-123');
    req.flush(mockRes);
  });
});
