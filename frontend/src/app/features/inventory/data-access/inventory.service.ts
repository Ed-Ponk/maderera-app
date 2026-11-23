import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpHeaders, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import {
  CompleteCostResponse,
  ConsolidatedVariantStock,
  CutResponse,
  KardexEntry,
  ListPendingCostsResponse,
  ListUnregularizedResponse,
  MovementResponse,
  RegisterAdjustmentRequest,
  RegisterCutRequest,
  RegisterExitRequest,
  RegisterIngressRequest,
  RegisterReversalRequest,
  StockBalanceItem
} from './inventory.models';

@Injectable({
  providedIn: 'root'
})
export class InventoryService {
  private readonly http = inject(HttpClient);

  getStock(warehouseId: string): Observable<StockBalanceItem[]> {
    const params = new HttpParams().set('warehouse_id', warehouseId);
    return this.http.get<StockBalanceItem[]>('/api/v1/inventory/stock', { params });
  }

  getConsolidatedStock(): Observable<ConsolidatedVariantStock[]> {
    return this.http.get<ConsolidatedVariantStock[]>('/api/v1/inventory/stock/consolidated');
  }

  getKardex(warehouseId: string, variantId: string, afterSeq?: number, limit?: number): Observable<KardexEntry[]> {
    let params = new HttpParams()
      .set('warehouse_id', warehouseId)
      .set('variant_id', variantId);
    if (afterSeq !== undefined && afterSeq > 0) {
      params = params.set('after_seq', afterSeq.toString());
    }
    if (limit !== undefined && limit > 0) {
      params = params.set('limit', limit.toString());
    }
    return this.http.get<KardexEntry[]>('/api/v1/inventory/kardex', { params });
  }

  registerIngress(req: RegisterIngressRequest, idempotencyKey: string): Observable<MovementResponse> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<MovementResponse>('/api/v1/inventory/ingress', req, { headers });
  }

  registerExit(req: RegisterExitRequest, idempotencyKey: string): Observable<MovementResponse> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<MovementResponse>('/api/v1/inventory/exit', req, { headers });
  }

  registerAdjustment(req: RegisterAdjustmentRequest, idempotencyKey: string): Observable<MovementResponse> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<MovementResponse>('/api/v1/inventory/adjust', req, { headers });
  }

  registerReversal(req: RegisterReversalRequest, idempotencyKey: string): Observable<MovementResponse> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<MovementResponse>('/api/v1/inventory/reversals', req, { headers });
  }

  getPendingCosts(warehouseId?: string, cursorSeq?: number, limit?: number): Observable<ListPendingCostsResponse> {
    let params = new HttpParams();
    if (warehouseId) {
      params = params.set('warehouse_id', warehouseId);
    }
    if (cursorSeq !== undefined && cursorSeq > 0) {
      params = params.set('cursor_seq', cursorSeq.toString());
    }
    if (limit !== undefined && limit > 0) {
      params = params.set('limit', limit.toString());
    }
    return this.http.get<ListPendingCostsResponse>('/api/v1/inventory/pending-costs', { params });
  }

  getOpeningPendingCosts(warehouseId?: string, cursorSeq?: number, limit?: number): Observable<ListPendingCostsResponse> {
    let params = new HttpParams();
    if (warehouseId) {
      params = params.set('warehouse_id', warehouseId);
    }
    if (cursorSeq !== undefined && cursorSeq > 0) {
      params = params.set('cursor', cursorSeq.toString());
    }
    if (limit !== undefined && limit > 0) {
      params = params.set('limit', limit.toString());
    }
    return this.http.get<ListPendingCostsResponse>('/api/v1/inventory/openings/pending-costs', { params });
  }

  completeLineCost(lineId: string, unitCost: string, idempotencyKey: string): Observable<CompleteCostResponse> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<CompleteCostResponse>(
      `/api/v1/inventory/movement-lines/${lineId}/cost`,
      { unit_cost: unitCost },
      { headers }
    );
  }

  getUnregularizedStock(warehouseId?: string): Observable<ListUnregularizedResponse> {
    let params = new HttpParams();
    if (warehouseId) {
      params = params.set('warehouse_id', warehouseId);
    }
    return this.http.get<ListUnregularizedResponse>('/api/v1/inventory/unregularized', { params });
  }

  registerCut(req: RegisterCutRequest, idempotencyKey: string): Observable<CutResponse> {
    const headers = new HttpHeaders({
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey
    });
    return this.http.post<CutResponse>('/api/v1/inventory/cuts', req, { headers });
  }
}
