import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { ConfirmImportResult, ValidateImportResult } from './inventory.models';

@Injectable({
  providedIn: 'root'
})
export class ImportsService {
  private readonly http = inject(HttpClient);

  downloadTemplate(): Observable<Blob> {
    return this.http.get('/api/v1/imports/template', {
      responseType: 'blob'
    });
  }

  uploadBatch(file: File, warehouseId: string, businessDate?: string): Observable<{ data: ValidateImportResult }> {
    const formData = new FormData();
    formData.append('file', file);
    formData.append('warehouse_id', warehouseId);
    if (businessDate) {
      formData.append('business_date', businessDate);
    }

    return this.http.post<{ data: ValidateImportResult }>('/api/v1/imports/batches', formData);
  }

  getBatch(batchId: string): Observable<{ data: ValidateImportResult }> {
    return this.http.get<{ data: ValidateImportResult }>(`/api/v1/imports/batches/${batchId}`);
  }

  confirmBatch(batchId: string, idempotencyKey: string): Observable<{ data: ConfirmImportResult }> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });

    return this.http.post<{ data: ConfirmImportResult }>(
      `/api/v1/imports/batches/${batchId}/confirm`,
      {},
      { headers }
    );
  }
}
