import { Component, inject, OnInit, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { UserService } from '../../core/services/user.service';
import { WarehouseService } from '../../core/services/warehouse.service';
import { UserItem } from '../../core/models/user.models';
import { Warehouse } from '../../core/models/warehouse.models';
import { UserRole } from '../../core/models/auth.models';

@Component({
  selector: 'app-users',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="page-header">
      <div>
        <h2 class="page-title">Administración de Usuarios</h2>
        <p class="page-subtitle">Gestiona colaboradores, roles y alcance de sedes</p>
      </div>
      <button class="btn btn-primary" (click)="openCreateModal()">
        + Nuevo Usuario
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
        <p class="state-text">Cargando usuarios...</p>
      </div>
    } @else {
      <div class="items-list">
        @for (u of users(); track u.id) {
          <div class="item-card" [class.item-inactive]="!u.is_active">
            <div class="item-card-header">
              <div>
                <h3 class="item-name">{{ u.full_name || 'Sin nombre' }}</h3>
                <span class="item-email">{{ u.email }}</span>
              </div>
              <div class="badges">
                <span class="badge" [ngClass]="'badge-' + u.role_id">{{ roleLabel(u.role_id) }}</span>
                <span class="badge" [class.badge-active]="u.is_active" [class.badge-inactive]="!u.is_active">
                  {{ u.is_active ? 'Activo' : 'Inactivo' }}
                </span>
              </div>
            </div>
            <div class="item-meta">
              <span class="meta-label">Sedes asignadas:</span>
              @if (u.role_id === 'dueño') {
                <span class="tag tag-all">Acceso Global (Todas)</span>
              } @else if (u.warehouses.length === 0) {
                <span class="tag tag-none">Ninguna</span>
              } @else {
                <div class="tags-list">
                  @for (w of u.warehouses; track w.id) {
                    <span class="tag">📍 {{ w.name }}</span>
                  }
                </div>
              }
            </div>
            @if (u.must_change_password) {
              <div class="warning-pill">⚠️ Debe cambiar clave en próximo ingreso</div>
            }
            <div class="card-actions">
              <button class="btn-action" (click)="openEditModal(u)">Editar</button>
              <button class="btn-action" (click)="onResetPassword(u)">Restablecer clave</button>
              @if (u.is_active) {
                <button class="btn-action btn-danger" (click)="onDeactivate(u)">Desactivar</button>
              } @else {
                <button class="btn-action btn-success" (click)="onActivate(u)">Activar</button>
              }
            </div>
          </div>
        }
      </div>
    }

    <!-- Modal: Create User -->
    @if (showCreateModal()) {
      <div class="modal-overlay">
        <div class="modal-card">
          <h3 class="modal-title">Registrar Nuevo Colaborador</h3>
          <form (ngSubmit)="submitCreate()">
            <div class="form-group">
              <label class="form-label">Correo electrónico</label>
              <input type="email" inputmode="email" autocomplete="off" required [(ngModel)]="newUser.email" name="email" class="form-control" placeholder="ejemplo@madererasjt.pe" />
            </div>
            <div class="form-group">
              <label class="form-label">Nombre completo</label>
              <input type="text" required [(ngModel)]="newUser.full_name" name="full_name" class="form-control" placeholder="Nombres y Apellidos" />
            </div>
            <div class="form-group">
              <label class="form-label">Rol en la empresa</label>
              <select [(ngModel)]="newUser.role_id" name="role_id" class="form-control">
                <option value="dueño">Dueño (Acceso total)</option>
                <option value="administrativo">Administrativo (Costos y reportes)</option>
                <option value="ventas">Ventas (Despachos y salidas)</option>
                <option value="encargado_almacen">Encargado de almacén (Recepción y patio)</option>
              </select>
            </div>
            @if (newUser.role_id !== 'dueño') {
              <div class="form-group">
                <label class="form-label">Sedes autorizadas</label>
                <div class="checkbox-group">
                  @for (w of allWarehouses(); track w.id) {
                    <label class="checkbox-item">
                      <input type="checkbox" [checked]="newUserWarehouseMap[w.id]" (change)="toggleNewUserWarehouse(w.id)" />
                      <span>{{ w.name }}</span>
                    </label>
                  }
                </div>
              </div>
            }
            <div class="modal-actions">
              <button type="button" class="btn-secondary" (click)="closeModals()">Cancelar</button>
              <button type="submit" class="btn-primary" [disabled]="isSubmitting()">Guardar usuario</button>
            </div>
          </form>
        </div>
      </div>
    }

    <!-- Modal: Temp Password -->
    @if (tempPasswordModal()) {
      <div class="modal-overlay">
        <div class="modal-card modal-highlight">
          <div class="key-icon">🔑</div>
          <h3 class="modal-title">Contraseña Temporal Generada</h3>
          <p class="temp-notice">
            Esta contraseña <strong>se muestra una única vez</strong>. Cópiala y entrégasela de forma segura al usuario.
          </p>
          <div class="temp-pwd-box">
            <code>{{ tempPasswordModal() }}</code>
            <button class="btn-copy" (click)="copyTempPassword()">
              {{ copiedText() ? '¡Copiado! ✓' : 'Copiar' }}
            </button>
          </div>
          <p class="temp-sub">El colaborador deberá cambiarla obligatoriamente en su primer inicio de sesión.</p>
          <button class="btn-primary full-width" (click)="closeTempPasswordModal()">Entendido y copiado</button>
        </div>
      </div>
    }

    <!-- Modal: Edit User -->
    @if (editingUser()) {
      <div class="modal-overlay">
        <div class="modal-card">
          <h3 class="modal-title">Editar Usuario</h3>
          <form (ngSubmit)="submitEdit()">
            <div class="form-group">
              <label class="form-label">Nombre completo</label>
              <input type="text" required [(ngModel)]="editForm.full_name" name="edit_full_name" class="form-control" />
            </div>
            <div class="form-group">
              <label class="form-label">Rol</label>
              <select [(ngModel)]="editForm.role_id" name="edit_role_id" class="form-control">
                <option value="dueño">Dueño</option>
                <option value="administrativo">Administrativo</option>
                <option value="ventas">Ventas</option>
                <option value="encargado_almacen">Encargado de almacén</option>
              </select>
            </div>
            @if (editForm.role_id !== 'dueño') {
              <div class="form-group">
                <label class="form-label">Sedes autorizadas</label>
                <div class="checkbox-group">
                  @for (w of allWarehouses(); track w.id) {
                    <label class="checkbox-item">
                      <input type="checkbox" [checked]="editUserWarehouseMap[w.id]" (change)="toggleEditUserWarehouse(w.id)" />
                      <span>{{ w.name }}</span>
                    </label>
                  }
                </div>
              </div>
            }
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
    .btn-primary.full-width { width: 100%; margin-top: var(--space-4); }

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
    .item-email { font-size: var(--font-sm); color: var(--text-tertiary); }
    .badges { display: flex; flex-direction: column; align-items: flex-end; gap: var(--space-1); }
    .badge { font-size: var(--font-xs); font-weight: 600; padding: 2px 8px; border-radius: var(--radius-sm); }
    .badge-dueño { background: var(--warning-100); color: #854d0e; }
    .badge-administrativo { background: var(--primary-100); color: #1e40af; }
    .badge-ventas { background: var(--success-100); color: var(--success-700); }
    .badge-encargado_almacen { background: #f3e8ff; color: #6b21a8; }
    .badge-active { background: var(--info-100); color: var(--info-700); }
    .badge-inactive { background: var(--danger-100); color: var(--danger-700); }

    .item-meta { margin-bottom: var(--space-3); font-size: var(--font-sm); }
    .meta-label { color: var(--text-tertiary); margin-right: var(--space-1); }
    .tags-list { display: inline-flex; flex-wrap: wrap; gap: var(--space-1); margin-top: var(--space-1); }
    .tag { background: var(--gray-100); color: var(--text-secondary); padding: 2px 8px; border-radius: var(--radius-sm); font-size: var(--font-xs); }
    .tag-all { background: var(--warning-100); color: #713f12; font-weight: 600; }
    .tag-none { color: var(--text-muted); font-style: italic; background: none; }

    .warning-pill { background: var(--warning-50); color: #92400e; border: 1px solid var(--warning-100); border-radius: var(--radius-md); padding: var(--space-2) var(--space-3); font-size: var(--font-xs); margin-bottom: var(--space-3); }

    .card-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); border-top: 1px solid var(--gray-100); padding-top: var(--space-3); }
    .btn-action { height: 36px; padding: 0 var(--space-3); background: var(--gray-100); border: 1px solid var(--border-medium); border-radius: var(--radius-md); color: var(--text-primary); font-size: var(--font-sm); font-weight: 500; cursor: pointer; transition: all var(--transition-fast); }
    .btn-action:hover { background: var(--gray-200); }
    .btn-danger { color: var(--danger-600); border-color: var(--danger-100); }
    .btn-danger:hover { background: var(--danger-50); }
    .btn-success { color: var(--success-600); border-color: var(--success-100); }
    .btn-success:hover { background: var(--success-50); }

    .modal-overlay { position: fixed; inset: 0; background: rgba(0,0,0,0.5); display: flex; justify-content: center; align-items: center; padding: var(--space-4); z-index: 100; animation: fadeIn 0.15s ease; }
    .modal-card { background: var(--surface-card); border-radius: var(--radius-xl); width: 100%; max-width: 480px; padding: var(--space-6); box-shadow: var(--shadow-lg); max-height: 90vh; overflow-y: auto; }
    .modal-highlight { text-align: center; }
    .modal-title { font-size: var(--font-lg); font-weight: 700; color: var(--text-primary); margin: 0 0 var(--space-4) 0; }
    .key-icon { font-size: 2.5rem; margin-bottom: var(--space-2); }
    .temp-notice { color: var(--text-tertiary); font-size: var(--font-base); line-height: 1.4; margin: 0 0 var(--space-4) 0; }
    .temp-pwd-box { background: var(--gray-50); border: 2px dashed var(--gray-300); border-radius: var(--radius-lg); padding: var(--space-3); display: flex; justify-content: space-between; align-items: center; gap: var(--space-2); margin-bottom: var(--space-3); }
    .temp-pwd-box code { font-size: var(--font-lg); font-weight: 700; color: var(--text-primary); letter-spacing: 0.05em; }
    .btn-copy { background: var(--primary-500); color: var(--white); border: none; padding: var(--space-2) var(--space-3); border-radius: var(--radius-md); font-size: var(--font-sm); font-weight: 600; cursor: pointer; }
    .temp-sub { font-size: var(--font-xs); color: var(--text-muted); margin: 0; }

    .form-group { display: flex; flex-direction: column; gap: var(--space-1); margin-bottom: var(--space-4); }
    .form-label { font-size: var(--font-sm); font-weight: 600; color: var(--text-secondary); }
    .form-control { height: 44px; padding: 0 var(--space-3); border: 1px solid var(--border-medium); border-radius: var(--radius-md); font-size: var(--font-base); color: var(--text-primary); outline: none; width: 100%; transition: all var(--transition-fast); }
    .form-control:focus { border-color: var(--primary-500); box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.12); }
    .checkbox-group { display: flex; flex-direction: column; gap: var(--space-2); padding: var(--space-2) 0; }
    .checkbox-item { display: flex; align-items: center; gap: var(--space-2); font-size: var(--font-base); color: var(--text-secondary); cursor: pointer; }
    .modal-actions { display: flex; justify-content: flex-end; gap: var(--space-2); margin-top: var(--space-5); }
    .btn-secondary { height: 44px; padding: 0 var(--space-4); background: var(--gray-100); color: var(--text-secondary); border: 1px solid var(--border-medium); border-radius: var(--radius-lg); font-weight: 600; cursor: pointer; transition: all var(--transition-fast); font-size: var(--font-base); }
    .btn-secondary:hover { background: var(--gray-200); }

    @media (min-width: 768px) {
      .page-title { font-size: var(--font-2xl); }
      .items-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(400px, 1fr)); }
    }
  `]
})
export class UsersComponent implements OnInit {
  private readonly userService = inject(UserService);
  private readonly warehouseService = inject(WarehouseService);

  users = signal<UserItem[]>([]);
  allWarehouses = signal<Warehouse[]>([]);
  isLoading = signal(true);
  isSubmitting = signal(false);
  errorMessage = signal<string | null>(null);
  successMessage = signal<string | null>(null);

  showCreateModal = signal(false);
  tempPasswordModal = signal<string | null>(null);
  copiedText = signal(false);

  newUser = {
    email: '',
    full_name: '',
    role_id: 'ventas' as UserRole
  };
  newUserWarehouseMap: Record<string, boolean> = {};

  editingUser = signal<UserItem | null>(null);
  editForm = {
    full_name: '',
    role_id: 'ventas' as UserRole
  };
  editUserWarehouseMap: Record<string, boolean> = {};

  ngOnInit(): void {
    this.loadData();
  }

  loadData(): void {
    this.isLoading.set(true);
    this.userService.list().subscribe({
      next: (users) => {
        this.users.set(users);
        this.isLoading.set(false);
      },
      error: (err) => {
        this.isLoading.set(false);
        this.errorMessage.set(err.error?.message || 'Error cargando usuarios.');
      }
    });

    this.warehouseService.listAll().subscribe({
      next: (whs) => this.allWarehouses.set(whs)
    });
  }

  roleLabel(role: string): string {
    switch (role) {
      case 'dueño': return 'Dueño';
      case 'administrativo': return 'Administrativo';
      case 'ventas': return 'Ventas';
      case 'encargado_almacen': return 'Encargado de almacén';
      default: return role;
    }
  }

  openCreateModal(): void {
    this.newUser = { email: '', full_name: '', role_id: 'ventas' };
    this.newUserWarehouseMap = {};
    this.errorMessage.set(null);
    this.showCreateModal.set(true);
  }

  toggleNewUserWarehouse(id: string): void {
    this.newUserWarehouseMap[id] = !this.newUserWarehouseMap[id];
  }

  submitCreate(): void {
    this.isSubmitting.set(true);
    this.errorMessage.set(null);

    const warehouseIds = Object.keys(this.newUserWarehouseMap).filter(k => this.newUserWarehouseMap[k]);

    this.userService.create({
      email: this.newUser.email,
      full_name: this.newUser.full_name,
      role_id: this.newUser.role_id,
      warehouse_ids: warehouseIds
    }).subscribe({
      next: (res) => {
        this.isSubmitting.set(false);
        this.showCreateModal.set(false);
        this.tempPasswordModal.set(res.temporary_password);
        this.copiedText.set(false);
        this.loadData();
      },
      error: (err) => {
        this.isSubmitting.set(false);
        this.errorMessage.set(err.error?.message || 'Error registrando usuario.');
      }
    });
  }

  copyTempPassword(): void {
    const pwd = this.tempPasswordModal();
    if (pwd) {
      navigator.clipboard.writeText(pwd).then(() => {
        this.copiedText.set(true);
      });
    }
  }

  closeTempPasswordModal(): void {
    this.tempPasswordModal.set(null);
    this.successMessage.set('Usuario registrado exitosamente.');
  }

  onResetPassword(u: UserItem): void {
    if (!confirm(`¿Restablecer la contraseña de ${u.full_name || u.email}?`)) return;

    this.errorMessage.set(null);
    this.userService.resetPassword(u.id).subscribe({
      next: (res) => {
        this.tempPasswordModal.set(res.temporary_password);
        this.copiedText.set(false);
        this.loadData();
      },
      error: (err) => {
        this.errorMessage.set(err.error?.message || 'Error al restablecer contraseña.');
      }
    });
  }

  onDeactivate(u: UserItem): void {
    if (!confirm(`¿Desactivar al usuario ${u.full_name || u.email}?`)) return;

    this.errorMessage.set(null);
    this.userService.deactivate(u.id).subscribe({
      next: () => {
        this.successMessage.set(`Usuario ${u.full_name || u.email} desactivado.`);
        this.loadData();
      },
      error: (err) => {
        this.errorMessage.set(err.error?.message || 'Error al desactivar usuario.');
      }
    });
  }

  onActivate(u: UserItem): void {
    this.errorMessage.set(null);
    this.userService.activate(u.id).subscribe({
      next: () => {
        this.successMessage.set(`Usuario ${u.full_name || u.email} activado.`);
        this.loadData();
      },
      error: (err) => {
        this.errorMessage.set(err.error?.message || 'Error al activar usuario.');
      }
    });
  }

  openEditModal(u: UserItem): void {
    this.editingUser.set(u);
    this.editForm = {
      full_name: u.full_name,
      role_id: u.role_id
    };
    this.editUserWarehouseMap = {};
    for (const w of u.warehouses) {
      this.editUserWarehouseMap[w.id] = true;
    }
  }

  toggleEditUserWarehouse(id: string): void {
    this.editUserWarehouseMap[id] = !this.editUserWarehouseMap[id];
  }

  submitEdit(): void {
    const u = this.editingUser();
    if (!u) return;

    this.isSubmitting.set(true);
    const warehouseIds = Object.keys(this.editUserWarehouseMap).filter(k => this.editUserWarehouseMap[k]);

    this.userService.update(u.id, {
      full_name: this.editForm.full_name,
      role_id: this.editForm.role_id,
      warehouse_ids: warehouseIds
    }).subscribe({
      next: () => {
        this.isSubmitting.set(false);
        this.editingUser.set(null);
        this.successMessage.set('Usuario actualizado correctamente.');
        this.loadData();
      },
      error: (err) => {
        this.isSubmitting.set(false);
        this.errorMessage.set(err.error?.message || 'Error actualizando usuario.');
      }
    });
  }

  closeModals(): void {
    this.showCreateModal.set(false);
    this.editingUser.set(null);
  }
}
