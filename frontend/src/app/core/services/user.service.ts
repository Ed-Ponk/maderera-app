import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { CreateUserResponse, UserItem } from '../models/user.models';

@Injectable({
  providedIn: 'root'
})
export class UserService {
  private readonly http = inject(HttpClient);

  list(): Observable<UserItem[]> {
    return this.http.get<UserItem[]>('/api/v1/users');
  }

  create(data: {
    email: string;
    full_name: string;
    role_id: string;
    warehouse_ids: string[];
  }): Observable<CreateUserResponse> {
    return this.http.post<CreateUserResponse>('/api/v1/users', data);
  }

  update(id: string, data: {
    full_name?: string;
    role_id?: string;
    is_active?: boolean;
    warehouse_ids?: string[];
  }): Observable<{ id: string; email: string; full_name: string; role_id: string; is_active: boolean }> {
    return this.http.patch<{ id: string; email: string; full_name: string; role_id: string; is_active: boolean }>(
      `/api/v1/users/${id}`,
      data
    );
  }

  resetPassword(id: string): Observable<{ temporary_password: string }> {
    return this.http.post<{ temporary_password: string }>(`/api/v1/users/${id}/reset-password`, {});
  }

  deactivate(id: string): Observable<{ status: string }> {
    return this.http.post<{ status: string }>(`/api/v1/users/${id}/deactivate`, {});
  }

  activate(id: string): Observable<{ status: string }> {
    return this.http.post<{ status: string }>(`/api/v1/users/${id}/activate`, {});
  }
}
