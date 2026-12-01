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
    <div class="page-header">
      <div>
        <h2 class="page-title">Administración de Sedes</h2>
        <p class="page-subtitle">Gestiona locales, patios de acopio y direcciones operativas</p>
      </div>
      <button class="btn btn-primary" (click)="openCreateModal()">
        + Nueva Sede
      </button>
    </div>

    @if (errorMessage()) {
      <div class="banner banner-error">{{ errorMessage() }}</div>
    }
    @if (successMessage()) {
      <div class="banner banner-success">{{ successMessage() }}</div>
    }

    @if (isLoading()) {
      <div class="state-container">
        <div class="state-spinner"></div>
        <p class="state-text">Cargando sedes...</p>
      </div>
    } @else {
      <div class="items-list">
        @for (w of warehouses(); track w.id) {
          <div class="item-card" [class.item-inactive]="!w.is_active">
            <div class="item-card-header">
              <div>
                <h3 class="item-name">📍 {{ w.name }}</h3>
                <span class="item-code">Código: {{ w.code }}</span>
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
            <div class="item-meta">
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

    <!-- Modal: Create -->
    @if (showCreateModal()) {
      <div class="modal-overlay">
        <div class="modal-card">
          <h3 class="modal-title">Registrar Nueva Sede</h3>
          <form (ngSubmit)="submitCreate()">
            <div class="form-group">
              <label class="form-label">Código corto (ej. SULLANA, PIURA)</label>
              <input type="text" required [(ngModel)]="newWarehouse.code" name="code" class="form-control" placeholder="Ej. PAITA, CHICLAYO, TALARA" />
            </div>
            <div class="form-group">
              <label class="form-label">Nombre de la sede</label>
              <input type="text" required [(ngModel)]="newWarehouse.name" name="name" class="form-control" placeholder="Nombre de la sede o tienda" />
            </div>
            <div class="form-group">
              <label class="form-label">Dirección física</label>
              <input type="text" [(ngModel)]="newWarehouse.address" name="address" class="form-control" placeholder="Calle, número, zona o referencia" />
            </div>
            <div class="modal-actions">
              <button type="button" class="btn-secondary" (click)="closeModals()">Cancelar</button>
              <button type="submit" class="btn-primary" [disabled]="isSubmitting()">Guardar sede</button>
            </div>
          </form>
        </div>
      </div>
    }

    <!-- Modal: Edit -->
    @if (editingWarehouse()) {
      <div class="modal-overlay">
        <div class="modal-card">
          <h3 class="modal-title">Editar Sede: {{ editingWarehouse()?.name }}</h3>
          <form (ngSubmit)="submitEdit()">
            <div class="form-group">
              <label class="form-label">Nombre</label>
              <input type="text" required [(ngModel)]="editForm.name" name="edit_name" class="form-control" />
            </div>
            <div class="form-group">
              <label class="form-label">Dirección física</label>
              <input type="text" [(ngModel)]="editForm.address" name="edit_address" class="form-control" placeholder="Completa la dirección física" />
            </div>
            <div class="form-group">
              <label class="checkbox-label">
                <input type="checkbox" [(ngModel)]="editForm.is_active" name="edit_is_active" />
                <span>Sede activa para operaciones</span>
              </label>
            </div>
            <div class="modal-actions">
              <button type="button" class="btn-secondary" (click)="closeModals()">Cancelar</button>
              <button type="submit" class="btn-primary" [disabled]="isSubmitting()">Guardar cambios</button>
            </div>
          </form>
        </div>
      </div>
    }
  `,
  styles: [`
    .page-header { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: var(--space-4); margin-bottom: var(--space-5); }
    .page-title { margin: 0 0 var(--space-1) 0; font-size: var(--font-xl); color: var(--text-primary); font-weight: 700; }
    .page-subtitle { margin: 0; color: var(--text-tertiary); font-size: var(--font-base); }

    .btn { display: inline-flex; align-items: center; gap: var(--space-2); border: none; border-radius: var(--radius-lg); font-weight: 600; cursor: pointer; transition: all var(--transition-fast); }
    .btn-primary { height: 44px; padding: 0 var(--space-4); background: var(--primary-500); color: var(--white); font-size: var(--font-base); }
    .btn-primary:hover { background: #1d4ed8; }

    .banner { padding: var(--space-3) var(--space-4); border-radius: var(--radius-lg); margin-bottom: var(--space-4); font-size: var(--font-base); }
    .banner-error { background: var(--danger-50); color: var(--danger-700); border-left: 4px solid var(--danger-500); }
    .banner-success { background: var(--success-50); color: var(--success-700); border-left: 4px solid var(--success-500); }

    .state-container { display: flex; flex-direction: column; align-items: center; padding: 3rem var(--space-4); gap: var(--space-3); }
    .state-spinner { width: 32px; height: 32px; border: 3px solid var(--gray-200); border-top-color: var(--primary-500); border-radius: 50%; animation: spin 0.8s linear infinite; }
    .state-text { font-size: var(--font-base); color: var(--text-tertiary); margin: 0; }

    .items-list { display: flex; flex-direction: column; gap: var(--space-3); }
    .item-card { background: var(--surface-card); border: 1px solid var(--border-light); border-radius: var(--radius-xl); padding: var(--space-4); box-shadow: var(--shadow-xs); }
    .item-inactive { opacity: 0.65; background: var(--gray-50); }
    .item-card-header { display: flex; justify-content: space-between; align-items: flex-start; gap: var(--space-2); margin-bottom: var(--space-3); }
    .item-name { margin: 0 0 2px 0; font-size: var(--font-md); color: var(--text-primary); font-weight: 600; }
    .item-code { font-size: var(--font-xs); color: var(--text-tertiary); font-weight: 600; text-transform: uppercase; }
    .badges { display: flex; flex-direction: column; align-items: flex-end; gap: var(--space-1); }
    .badge { font-size: var(--font-xs); font-weight: 600; padding: 2px 8px; border-radius: var(--radius-sm); }
    .badge-main { background: var(--warning-100); color: #854d0e; }
    .badge-active { background: var(--info-100); color: var(--info-700); }
    .badge-inactive { background: var(--danger-100); color: var(--danger-700); }

    .item-meta { margin-bottom: var(--space-3); font-size: var(--font-base); }
    .meta-label { color: var(--text-tertiary); margin-right: var(--space-1); font-size: var(--font-sm); }
    .address-text { color: var(--text-primary); font-weight: 500; }
    .address-empty { color: #b45309; font-style: italic; font-size: var(--font-sm); }

    .card-actions { border-top: 1px solid var(--gray-100); padding-top: var(--space-3); }
    .btn-action { height: 36px; padding: 0 var(--space-3); background: var(--gray-100); border: 1px solid var(--border-medium); border-radius: var(--radius-md); color: var(--text-primary); font-size: var(--font-sm); font-weight: 500; cursor: pointer; transition: all var(--transition-fast); }
    .btn-action:hover { background: var(--gray-200); }

    .modal-overlay { position: fixed; inset: 0; background: rgba(0,0,0,0.5); display: flex; justify-content: center; align-items: center; padding: var(--space-4); z-index: 100; animation: fadeIn 0.15s ease; }
    .modal-card { background: var(--surface-card); border-radius: var(--radius-xl); width: 100%; max-width: 480px; padding: var(--space-6); box-shadow: var(--shadow-lg); }
    .modal-title { font-size: var(--font-lg); font-weight: 700; color: var(--text-primary); margin: 0 0 var(--space-4) 0; }
    .form-group { display: flex; flex-direction: column; gap: var(--space-1); margin-bottom: var(--space-4); }
    .form-label { font-size: var(--font-sm); font-weight: 600; color: var(--text-secondary); }
    .form-control { height: 44px; padding: 0 var(--space-3); border: 1px solid var(--border-medium); border-radius: var(--radius-md); font-size: var(--font-base); color: var(--text-primary); outline: none; width: 100%; transition: all var(--transition-fast); }
    .form-control:focus { border-color: var(--primary-500); box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.12); }
    .checkbox-label { display: flex; align-items: center; gap: var(--space-2); font-size: var(--font-base); cursor: pointer; }
    .modal-actions { display: flex; justify-content: flex-end; gap: var(--space-2); margin-top: var(--space-5); }
    .btn-secondary { height: 44px; padding: 0 var(--space-4); background: var(--gray-100); color: var(--text-secondary); border: 1px solid var(--border-medium); border-radius: var(--radius-lg); font-weight: 600; cursor: pointer; font-size: var(--font-base); }
    .btn-secondary:hover { background: var(--gray-200); }

    @media (min-width: 768px) {
      .page-title { font-size: var(--font-2xl); }
      .items-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(380px, 1fr)); }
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
