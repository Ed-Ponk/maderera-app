import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpHeaders, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import {
  CancelTransferPayload,
  DispatchTransferPayload,
  ReceiveTransferPayload,
  Transfer,
  TransferStatus
} from './transfers.models';

@Injectable({
  providedIn: 'root'
})
export class TransfersService {
  private readonly http = inject(HttpClient);

  getTransfers(filter?: {
    warehouse_id?: string;
    status?: TransferStatus;
    limit?: number;
    offset?: number;
  }): Observable<Transfer[]> {
    let params = new HttpParams();
    if (filter?.warehouse_id) {
      params = params.set('warehouse_id', filter.warehouse_id);
    }
    if (filter?.status) {
      params = params.set('status', filter.status);
    }
    if (filter?.limit !== undefined) {
      params = params.set('limit', filter.limit.toString());
    }
    if (filter?.offset !== undefined) {
      params = params.set('offset', filter.offset.toString());
    }
    return this.http.get<Transfer[]>('/api/v1/transfers', { params });
  }

  getTransfer(id: string): Observable<Transfer> {
    return this.http.get<Transfer>(`/api/v1/transfers/${id}`);
  }

  dispatchTransfer(payload: DispatchTransferPayload, idempotencyKey: string): Observable<any> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<any>('/api/v1/transfers', payload, { headers });
  }

  receiveTransfer(id: string, payload: ReceiveTransferPayload, idempotencyKey: string): Observable<any> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<any>(`/api/v1/transfers/${id}/receive`, payload, { headers });
  }

  cancelTransfer(id: string, payload: CancelTransferPayload, idempotencyKey: string): Observable<any> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<any>(`/api/v1/transfers/${id}/cancel`, payload, { headers });
  }
}
