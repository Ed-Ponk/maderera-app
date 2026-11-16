import { Component, inject, OnInit, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { WarehouseService } from '../../core/services/warehouse.service';
import { Warehouse } from '../../core/models/warehouse.models';

@Component({
  selector: 'app-warehouses',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="warehouses-container">
      <div class="page-header">
        <div>
          <h2>Administración de Sedes</h2>
          <p class="subtitle">Gestiona locales, patios de acopio y direcciones operativas</p>
        </div>
        <button class="btn-primary" (click)="openCreateModal()">
          + Nueva Sede
        </button>
      </div>

      @if (errorMessage()) {
        <div class="banner banner-error">
          {{ errorMessage() }}
        </div>
      }
      @if (successMessage()) {
        <div class="banner banner-success">
          {{ successMessage() }}
        </div>
      }

      @if (isLoading()) {
        <div class="loading-state">
          <span class="spinner"></span> Cargando sedes...
        </div>
      } @else {
        <div class="warehouses-list">
          @for (w of warehouses(); track w.id) {
            <div class="warehouse-card" [class.wh-inactive]="!w.is_active">
              <div class="wh-header">
                <div>
                  <h3 class="wh-name">📍 {{ w.name }}</h3>
                  <span class="wh-code">Código: {{ w.code }}</span>
                </div>
                <div class="badges">
                  @if (w.is_main) {
                    <span class="badge badge-main">Principal</span>
                  }
                  <span class="badge" [class.badge-active]="w.is_active" [class.badge-inactive]="!w.is_active">
                    {{ w.is_active ? 'Activa' : 'Inactiva' }}
                  </span>
                </div>
              </div>

              <div class="wh-details">
                <span class="meta-label">Dirección física:</span>
                @if (w.address) {
                  <span class="address-text">{{ w.address }}</span>
                } @else {
                  <span class="address-empty">⚠️ Dirección pendiente de completar</span>
                }
              </div>

              <div class="card-actions">
                <button class="btn-action" (click)="openEditModal(w)">
                  {{ w.address ? 'Editar sede' : 'Completar dirección' }}
                </button>
              </div>
            </div>
          }
        </div>
      }

      <!-- Modal: Crear Sede -->
      @if (showCreateModal()) {
        <div class="modal-overlay">
          <div class="modal-card">
            <h3>Registrar Nueva Sede</h3>
            <form (ngSubmit)="submitCreate()">
              <div class="form-group">
                <label>Código corto (ej. SULLANA, PIURA)</label>
                <input
                  type="text"
                  required
                  [(ngModel)]="newWarehouse.code"
                  name="code"
                  class="form-control"
                  placeholder="Ej. PAITA, CHICLAYO, TALARA"
                />
              </div>

              <div class="form-group">
                <label>Nombre de la sede</label>
                <input
                  type="text"
                  required
                  [(ngModel)]="newWarehouse.name"
                  name="name"
                  class="form-control"
                  placeholder="Nombre de la sede o tienda"
                />
              </div>

              <div class="form-group">
                <label>Dirección física</label>
                <input
                  type="text"
                  [(ngModel)]="newWarehouse.address"
                  name="address"
                  class="form-control"
                  placeholder="Calle, número, zona o referencia"
                />
              </div>

              <div class="modal-actions">
                <button type="button" class="btn-secondary" (click)="closeModals()">Cancelar</button>
                <button type="submit" class="btn-primary" [disabled]="isSubmitting()">
                  Guardar sede
                </button>
              </div>
            </form>
          </div>
        </div>
      }

      <!-- Modal: Editar Sede -->
      @if (editingWarehouse()) {
        <div class="modal-overlay">
          <div class="modal-card">
            <h3>Editar Sede: {{ editingWarehouse()?.name }}</h3>
            <form (ngSubmit)="submitEdit()">
              <div class="form-group">
                <label>Nombre</label>
                <input
                  type="text"
                  required
                  [(ngModel)]="editForm.name"
                  name="edit_name"
                  class="form-control"
                />
              </div>

              <div class="form-group">
                <label>Dirección física</label>
                <input
                  type="text"
                  [(ngModel)]="editForm.address"
                  name="edit_address"
                  class="form-control"
                  placeholder="Completa la dirección física"
                />
              </div>

              <div class="form-group">
                <label class="checkbox-label">
                  <input
                    type="checkbox"
                    [(ngModel)]="editForm.is_active"
                    name="edit_is_active"
                  />
                  <span>Sede activa para operaciones</span>
                </label>
              </div>

              <div class="modal-actions">
                <button type="button" class="btn-secondary" (click)="closeModals()">Cancelar</button>
                <button type="submit" class="btn-primary" [disabled]="isSubmitting()">
                  Guardar cambios
                </button>
              </div>
            </form>
          </div>
        </div>
      }
    </div>
  `,
  styles: [`
    .warehouses-container {
      max-width: 600px;
      margin: 0 auto;
      padding: 1rem;
    }
    .page-header {
      display: flex;
      flex-wrap: wrap;
      justify-content: space-between;
      align-items: center;
      gap: 1rem;
      margin-bottom: 1.25rem;
    }
    h2 {
      margin: 0 0 0.25rem 0;
      font-size: 1.35rem;
      color: #1e293b;
    }
    .subtitle {
      margin: 0;
      color: #64748b;
      font-size: 0.875rem;
    }
    .btn-primary {
      height: 44px;
      padding: 0 1rem;
      background: #2563eb;
      color: #fff;
      border: none;
      border-radius: 8px;
      font-weight: 600;
      cursor: pointer;
    }
    .btn-secondary {
      height: 44px;
      padding: 0 1rem;
      background: #e2e8f0;
      color: #334155;
      border: none;
      border-radius: 8px;
      font-weight: 600;
      cursor: pointer;
    }
    .banner {
      padding: 0.75rem 1rem;
      border-radius: 8px;
      margin-bottom: 1rem;
      font-size: 0.875rem;
    }
    .banner-error { background: #fee2e2; color: #991b1b; border-left: 4px solid #ef4444; }
    .banner-success { background: #dcfce7; color: #166534; border-left: 4px solid #22c55e; }
    .warehouses-list {
      display: flex;
      flex-direction: column;
      gap: 0.875rem;
    }
    .warehouse-card {
      background: #ffffff;
      border: 1px solid #e2e8f0;
      border-radius: 10px;
      padding: 1rem;
      box-shadow: 0 1px 3px rgba(0,0,0,0.05);
    }
    .wh-inactive { opacity: 0.7; background: #f8fafc; }
    .wh-header {
      display: flex;
      justify-content: space-between;
      align-items: flex-start;
      gap: 0.5rem;
      margin-bottom: 0.75rem;
    }
    .wh-name {
      margin: 0 0 0.15rem 0;
      font-size: 1.05rem;
      color: #0f172a;
    }
    .wh-code {
      font-size: 0.75rem;
      color: #64748b;
      font-weight: 600;
      text-transform: uppercase;
    }
    .badges {
      display: flex;
      flex-direction: column;
      align-items: flex-end;
      gap: 0.25rem;
    }
    .badge {
      font-size: 0.7rem;
      font-weight: 600;
      padding: 0.15rem 0.45rem;
      border-radius: 4px;
    }
    .badge-main { background: #fef08a; color: #854d0e; }
    .badge-active { background: #e0f2fe; color: #0369a1; }
    .badge-inactive { background: #fee2e2; color: #991b1b; }
    .wh-details {
      margin-bottom: 0.75rem;
      font-size: 0.875rem;
    }
    .meta-label { color: #64748b; margin-right: 0.35rem; font-size: 0.8125rem; }
    .address-text { color: #1e293b; font-weight: 500; }
    .address-empty { color: #b45309; font-style: italic; font-size: 0.8125rem; }
    .card-actions {
      border-top: 1px solid #f1f5f9;
      padding-top: 0.75rem;
    }
    .btn-action {
      height: 38px;
      padding: 0 0.875rem;
      background: #f1f5f9;
      border: 1px solid #cbd5e1;
      border-radius: 6px;
      color: #1e293b;
      font-size: 0.8125rem;
      font-weight: 500;
      cursor: pointer;
    }
    .btn-action:hover { background: #e2e8f0; }
    /* Modal styles */
    .modal-overlay {
      position: fixed;
      top: 0; left: 0; right: 0; bottom: 0;
      background: rgba(0,0,0,0.5);
      display: flex;
      justify-content: center;
      align-items: center;
      padding: 1rem;
      z-index: 100;
    }
    .modal-card {
      background: #fff;
      border-radius: 12px;
      width: 100%;
      max-width: 440px;
      padding: 1.5rem;
      box-shadow: 0 10px 25px rgba(0,0,0,0.15);
    }
    .form-group {
      display: flex;
      flex-direction: column;
      gap: 0.35rem;
      margin-bottom: 1rem;
    }
    .form-group label {
      font-size: 0.8125rem;
      font-weight: 600;
      color: #334155;
    }
    .form-control {
      height: 44px;
      padding: 0 0.75rem;
      border: 1px solid #cbd5e1;
      border-radius: 6px;
      font-size: 0.9375rem;
    }
    .checkbox-label {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      cursor: pointer;
    }
    .modal-actions {
      display: flex;
      justify-content: flex-end;
      gap: 0.5rem;
      margin-top: 1.25rem;
    }
  `]
})
export class WarehousesComponent implements OnInit {
  private readonly warehouseService = inject(WarehouseService);

  warehouses = signal<Warehouse[]>([]);
  isLoading = signal(true);
  isSubmitting = signal(false);
  errorMessage = signal<string | null>(null);
  successMessage = signal<string | null>(null);

  showCreateModal = signal(false);
  newWarehouse = {
    code: '',
    name: '',
    address: '',
    is_main: false
  };

  editingWarehouse = signal<Warehouse | null>(null);
  editForm = {
    name: '',
    address: '',
    is_active: true
  };

  ngOnInit(): void {
    this.loadData();
  }

  loadData(): void {
    this.isLoading.set(true);
    this.warehouseService.listAll().subscribe({
      next: (whs) => {
        this.warehouses.set(whs);
        this.isLoading.set(false);
      },
      error: (err) => {
        this.isLoading.set(false);
        this.errorMessage.set(err.error?.message || 'Error cargando sedes.');
      }
    });
  }

  openCreateModal(): void {
    this.newWarehouse = { code: '', name: '', address: '', is_main: false };
    this.errorMessage.set(null);
    this.showCreateModal.set(true);
  }

  submitCreate(): void {
    this.isSubmitting.set(true);
    this.errorMessage.set(null);

    this.warehouseService.create(this.newWarehouse).subscribe({
      next: () => {
        this.isSubmitting.set(false);
        this.showCreateModal.set(false);
        this.successMessage.set('Sede creada exitosamente.');
        this.loadData();
      },
      error: (err) => {
        this.isSubmitting.set(false);
        this.errorMessage.set(err.error?.message || 'Error creando sede.');
      }
    });
  }

  openEditModal(w: Warehouse): void {
    this.editingWarehouse.set(w);
    this.editForm = {
      name: w.name,
      address: w.address,
      is_active: w.is_active
    };
  }

  submitEdit(): void {
    const w = this.editingWarehouse();
    if (!w) return;

    this.isSubmitting.set(true);
    this.warehouseService.update(w.id, this.editForm).subscribe({
      next: () => {
        this.isSubmitting.set(false);
        this.editingWarehouse.set(null);
        this.successMessage.set('Sede actualizada correctamente.');
        this.loadData();
      },
      error: (err) => {
        this.isSubmitting.set(false);
        this.errorMessage.set(err.error?.message || 'Error actualizando sede.');
      }
    });
  }

  closeModals(): void {
    this.showCreateModal.set(false);
    this.editingWarehouse.set(null);
  }
}
