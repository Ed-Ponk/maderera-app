import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import { AttributeDefinition, Product, ProductType, Variant } from '../models/catalog.models';

@Injectable({
  providedIn: 'root'
})
export class CatalogService {
  private readonly http = inject(HttpClient);

  listProductTypes(): Observable<ProductType[]> {
    return this.http.get<ProductType[]>('/api/v1/catalog/types');
  }

  listAttributeDefinitions(productTypeId: string): Observable<AttributeDefinition[]> {
    return this.http.get<AttributeDefinition[]>(`/api/v1/catalog/types/${productTypeId}/attributes`);
  }

  listProducts(productTypeId?: string): Observable<Product[]> {
    let params = new HttpParams();
    if (productTypeId) {
      params = params.set('product_type_id', productTypeId);
    }
    return this.http.get<Product[]>('/api/v1/catalog/products', { params });
  }

  listVariants(productTypeId?: string, productId?: string, activeOnly: boolean = false): Observable<Variant[]> {
    let params = new HttpParams();
    if (productTypeId) {
      params = params.set('product_type_id', productTypeId);
    }
    if (productId) {
      params = params.set('product_id', productId);
    }
    if (activeOnly) {
      params = params.set('active_only', 'true');
    }
    return this.http.get<Variant[]>('/api/v1/catalog/variants', { params });
  }

  getVariantById(id: string): Observable<Variant> {
    return this.http.get<Variant>(`/api/v1/catalog/variants/${id}`);
  }

  createVariant(data: {
    product_id: string;
    sku?: string;
    attributes: Record<string, any>;
  }): Observable<Variant> {
    return this.http.post<Variant>('/api/v1/catalog/variants', data);
  }

  updateVariant(id: string, data: { attributes: Record<string, any> }): Observable<Variant> {
    return this.http.put<Variant>(`/api/v1/catalog/variants/${id}`, data);
  }

  setVariantPrice(variantId: string, warehouseId: string, price: string): Observable<{ message: string }> {
    return this.http.post<{ message: string }>(`/api/v1/catalog/variants/${variantId}/prices`, {
      warehouse_id: warehouseId,
      price
    });
  }
}
