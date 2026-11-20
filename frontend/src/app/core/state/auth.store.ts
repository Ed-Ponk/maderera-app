import { Injectable, computed, signal } from '@angular/core';
import { AuthUser, UserRole } from '../models/auth.models';
import { Warehouse } from '../models/warehouse.models';

@Injectable({
  providedIn: 'root'
})
export class AuthStore {
  // Estado en memoria estricto (cero tokens en localStorage / sessionStorage)
  readonly accessToken = signal<string | null>(null);
  readonly user = signal<AuthUser | null>(null);
  readonly availableWarehouses = signal<Warehouse[]>([]);
  readonly activeWarehouse = signal<Warehouse | null>(null);
  readonly isInitializing = signal<boolean>(true);

  // Computados reactivos
  readonly isAuthenticated = computed(() => !!this.accessToken() && !!this.user());
  readonly role = computed<UserRole | null>(() => this.user()?.role ?? null);
  readonly mustChangePassword = computed(() => this.user()?.mustChangePassword ?? false);
  readonly isOwner = computed(() => this.role() === 'dueño');
  readonly canViewCosts = computed(() => {
    const r = this.role();
    return r === 'dueño' || r === 'administrativo';
  });
  readonly canViewHealthDetails = computed(() => {
    const r = this.role();
    return r === 'dueño' || r === 'administrativo';
  });

  setSession(token: string, user: AuthUser): void {
    this.accessToken.set(token);
    this.user.set(user);
  }

  setAccessToken(token: string): void {
    this.accessToken.set(token);
  }

  setWarehouses(warehouses: Warehouse[]): void {
    this.availableWarehouses.set(warehouses);
    // Si no hay sede activa o la actual ya no está disponible, seleccionar la primera activa
    const current = this.activeWarehouse();
    if (!current || !warehouses.some(w => w.id === current.id)) {
      const defaultWh = warehouses.find(w => w.is_main) ?? warehouses[0] ?? null;
      this.activeWarehouse.set(defaultWh);
    }
  }

  setActiveWarehouse(warehouse: Warehouse): void {
    this.activeWarehouse.set(warehouse);
  }

  clearSession(): void {
    this.accessToken.set(null);
    this.user.set(null);
    this.availableWarehouses.set([]);
    this.activeWarehouse.set(null);
  }

  setInitializing(val: boolean): void {
    this.isInitializing.set(val);
  }
}
