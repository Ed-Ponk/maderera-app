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
    <div class="users-container">
      <div class="page-header">
        <div>
          <h2>Administración de Usuarios</h2>
          <p class="subtitle">Gestiona colaboradores, roles y alcance de sedes</p>
        </div>
        <button class="btn-primary" (click)="openCreateModal()">
          + Nuevo Usuario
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
          <span class="spinner"></span> Cargando usuarios...
        </div>
      } @else {
        <div class="users-list">
          @for (u of users(); track u.id) {
            <div class="user-card" [class.user-inactive]="!u.is_active">
              <div class="user-card-header">
                <div>
                  <h3 class="user-name">{{ u.full_name || 'Sin nombre' }}</h3>
                  <span class="user-email">{{ u.email }}</span>
                </div>
                <div class="badges">
                  <span class="badge" [ngClass]="'badge-' + u.role_id">
                    {{ roleLabel(u.role_id) }}
                  </span>
                  <span class="badge" [class.badge-active]="u.is_active" [class.badge-inactive]="!u.is_active">
                    {{ u.is_active ? 'Activo' : 'Inactivo' }}
                  </span>
                </div>
              </div>

              <div class="user-warehouses">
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
                <div class="warning-pill">
                  ⚠️ Debe cambiar clave en próximo ingreso
                </div>
              }

              <div class="card-actions">
                <button class="btn-action" (click)="openEditModal(u)">
                  Editar
                </button>
                <button class="btn-action" (click)="onResetPassword(u)">
                  Restablecer clave
                </button>
                @if (u.is_active) {
                  <button class="btn-action btn-danger" (click)="onDeactivate(u)">
                    Desactivar
                  </button>
                } @else {
                  <button class="btn-action btn-success" (click)="onActivate(u)">
                    Activar
                  </button>
                }
              </div>
            </div>
          }
        </div>
      }

      <!-- Modal: Crear Usuario -->
      @if (showCreateModal()) {
        <div class="modal-overlay">
          <div class="modal-card">
            <h3>Registrar Nuevo Colaborador</h3>
            <form (ngSubmit)="submitCreate()">
              <div class="form-group">
                <label>Correo electrónico</label>
                <input
                  type="email"
                  inputmode="email"
                  autocomplete="off"
                  required
                  [(ngModel)]="newUser.email"
                  name="email"
                  class="form-control"
                  placeholder="ejemplo@madererasjt.pe"
                />
              </div>

              <div class="form-group">
                <label>Nombre completo</label>
                <input
                  type="text"
                  required
                  [(ngModel)]="newUser.full_name"
                  name="full_name"
                  class="form-control"
                  placeholder="Nombres y Apellidos"
                />
              </div>

              <div class="form-group">
                <label>Rol en la empresa</label>
                <select [(ngModel)]="newUser.role_id" name="role_id" class="form-control">
                  <option value="dueño">Dueño (Acceso total)</option>
                  <option value="administrativo">Administrativo (Costos y reportes)</option>
                  <option value="ventas">Ventas (Despachos y salidas)</option>
                  <option value="encargado_almacen">Encargado de almacén (Recepción y patio)</option>
                </select>
              </div>

              @if (newUser.role_id !== 'dueño') {
                <div class="form-group">
                  <label>Sedes autorizadas</label>
                  <div class="checkbox-group">
                    @for (w of allWarehouses(); track w.id) {
                      <label class="checkbox-item">
                        <input
                          type="checkbox"
                          [checked]="newUserWarehouseMap[w.id]"
                          (change)="toggleNewUserWarehouse(w.id)"
                        />
                        <span>{{ w.name }}</span>
                      </label>
                    }
                  </div>
                </div>
              }

              <div class="modal-actions">
                <button type="button" class="btn-secondary" (click)="closeModals()">Cancelar</button>
                <button type="submit" class="btn-primary" [disabled]="isSubmitting()">
                  Guardar usuario
                </button>
              </div>
            </form>
          </div>
        </div>
      }

      <!-- Modal: Mostrar Contraseña Temporal (Un solo uso) -->
      @if (tempPasswordModal()) {
        <div class="modal-overlay">
          <div class="modal-card modal-highlight">
            <div class="key-icon">🔑</div>
            <h3>Contraseña Temporal Generada</h3>
            <p class="temp-notice">
              Esta contraseña <strong>se muestra una única vez</strong>. Cópiala y entrégasela de forma segura al usuario.
            </p>

            <div class="temp-pwd-box">
              <code>{{ tempPasswordModal() }}</code>
              <button class="btn-copy" (click)="copyTempPassword()">
                {{ copiedText() ? '¡Copiado! ✓' : 'Copiar' }}
              </button>
            </div>

            <p class="temp-sub">
              El colaborador deberá cambiarla obligatoriamente en su primer inicio de sesión.
            </p>

            <button class="btn-primary full-width" (click)="closeTempPasswordModal()">
              Entendido y copiado
            </button>
          </div>
        </div>
      }

      <!-- Modal: Editar Usuario -->
      @if (editingUser()) {
        <div class="modal-overlay">
          <div class="modal-card">
            <h3>Editar Usuario</h3>
            <form (ngSubmit)="submitEdit()">
              <div class="form-group">
                <label>Nombre completo</label>
                <input
                  type="text"
                  required
                  [(ngModel)]="editForm.full_name"
                  name="edit_full_name"
                  class="form-control"
                />
              </div>

              <div class="form-group">
                <label>Rol</label>
                <select [(ngModel)]="editForm.role_id" name="edit_role_id" class="form-control">
                  <option value="dueño">Dueño</option>
                  <option value="administrativo">Administrativo</option>
                  <option value="ventas">Ventas</option>
                  <option value="encargado_almacen">Encargado de almacén</option>
                </select>
              </div>

              @if (editForm.role_id !== 'dueño') {
                <div class="form-group">
                  <label>Sedes autorizadas</label>
                  <div class="checkbox-group">
                    @for (w of allWarehouses(); track w.id) {
                      <label class="checkbox-item">
                        <input
                          type="checkbox"
                          [checked]="editUserWarehouseMap[w.id]"
                          (change)="toggleEditUserWarehouse(w.id)"
                        />
                        <span>{{ w.name }}</span>
                      </label>
                    }
                  </div>
                </div>
              }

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
    .users-container {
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
      font-size: 0.9375rem;
    }
    .btn-primary:hover { background: #1d4ed8; }
    .btn-primary.full-width { width: 100%; margin-top: 1rem; }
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
    .users-list {
      display: flex;
      flex-direction: column;
      gap: 0.875rem;
    }
    .user-card {
      background: #ffffff;
      border: 1px solid #e2e8f0;
      border-radius: 10px;
      padding: 1rem;
      box-shadow: 0 1px 3px rgba(0,0,0,0.05);
    }
    .user-inactive { opacity: 0.7; background: #f8fafc; }
    .user-card-header {
      display: flex;
      justify-content: space-between;
      align-items: flex-start;
      gap: 0.5rem;
      margin-bottom: 0.75rem;
    }
    .user-name {
      margin: 0 0 0.15rem 0;
      font-size: 1rem;
      color: #0f172a;
    }
    .user-email {
      font-size: 0.8125rem;
      color: #64748b;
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
    .badge-dueño { background: #fef08a; color: #854d0e; }
    .badge-administrativo { background: #dbeafe; color: #1e40af; }
    .badge-ventas { background: #dcfce7; color: #166534; }
    .badge-encargado_almacen { background: #f3e8ff; color: #6b21a8; }
    .badge-active { background: #e0f2fe; color: #0369a1; }
    .badge-inactive { background: #fee2e2; color: #991b1b; }
    .user-warehouses {
      margin-bottom: 0.75rem;
      font-size: 0.8125rem;
    }
    .meta-label {
      color: #64748b;
      margin-right: 0.35rem;
    }
    .tags-list {
      display: inline-flex;
      flex-wrap: wrap;
      gap: 0.35rem;
      margin-top: 0.25rem;
    }
    .tag {
      background: #f1f5f9;
      color: #334155;
      padding: 0.15rem 0.45rem;
      border-radius: 4px;
      font-size: 0.75rem;
    }
    .tag-all { background: #fef9c3; color: #713f12; font-weight: 600; }
    .tag-none { color: #94a3b8; font-style: italic; }
    .warning-pill {
      background: #fffbeb;
      color: #92400e;
      border: 1px solid #fef3c7;
      border-radius: 6px;
      padding: 0.4rem 0.6rem;
      font-size: 0.75rem;
      margin-bottom: 0.75rem;
    }
    .card-actions {
      display: flex;
      flex-wrap: wrap;
      gap: 0.5rem;
      border-top: 1px solid #f1f5f9;
      padding-top: 0.75rem;
    }
    .btn-action {
      height: 38px;
      padding: 0 0.75rem;
      background: #f1f5f9;
      border: 1px solid #cbd5e1;
      border-radius: 6px;
      color: #1e293b;
      font-size: 0.8125rem;
      font-weight: 500;
      cursor: pointer;
    }
    .btn-action:hover { background: #e2e8f0; }
    .btn-danger { color: #dc2626; border-color: #fca5a5; }
    .btn-danger:hover { background: #fee2e2; }
    .btn-success { color: #16a34a; border-color: #86efac; }
    .btn-success:hover { background: #dcfce7; }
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
      max-height: 90vh;
      overflow-y: auto;
    }
    .modal-highlight { text-align: center; }
    .key-icon { font-size: 2.5rem; margin-bottom: 0.5rem; }
    .temp-notice {
      color: #64748b;
      font-size: 0.875rem;
      line-height: 1.4;
      margin: 0.5rem 0 1rem 0;
    }
    .temp-pwd-box {
      background: #f8fafc;
      border: 2px dashed #94a3b8;
      border-radius: 8px;
      padding: 0.75rem;
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 0.5rem;
      margin-bottom: 0.75rem;
    }
    .temp-pwd-box code {
      font-size: 1.15rem;
      font-weight: 700;
      color: #0f172a;
      letter-spacing: 0.05em;
    }
    .btn-copy {
      background: #0284c7;
      color: #fff;
      border: none;
      padding: 0.4rem 0.75rem;
      border-radius: 6px;
      font-size: 0.8125rem;
      font-weight: 600;
      cursor: pointer;
    }
    .temp-sub { font-size: 0.75rem; color: #94a3b8; margin: 0; }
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
    .checkbox-group {
      display: flex;
      flex-direction: column;
      gap: 0.5rem;
      padding: 0.5rem 0;
    }
    .checkbox-item {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      font-size: 0.875rem;
      color: #334155;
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
