import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { Warehouse } from '../models/warehouse.models';

@Injectable({
  providedIn: 'root'
})
export class WarehouseService {
  private readonly http = inject(HttpClient);

  listAll(): Observable<Warehouse[]> {
    return this.http.get<Warehouse[]>('/api/v1/warehouses');
  }

  listMyWarehouses(): Observable<Warehouse[]> {
    return this.http.get<Warehouse[]>('/api/v1/warehouses/my-warehouses');
  }

  create(data: {
    code: string;
    name: string;
    address: string;
    is_main: boolean;
  }): Observable<Warehouse> {
    return this.http.post<Warehouse>('/api/v1/warehouses', data);
  }

  update(id: string, data: {
    name: string;
    address: string;
    is_active: boolean;
  }): Observable<Warehouse> {
    return this.http.patch<Warehouse>(`/api/v1/warehouses/${id}`, data);
  }
}
