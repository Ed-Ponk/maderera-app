import { Routes } from '@angular/router';
import { authGuard } from './core/guards/auth.guard';
import { roleGuard } from './core/guards/role.guard';
import { passwordChangeGuard } from './core/guards/password-change.guard';

export const routes: Routes = [
  {
    path: 'login',
    loadComponent: () => import('./features/login/login.component').then((m) => m.LoginComponent)
  },
  {
    path: 'cambiar-clave',
    canActivate: [passwordChangeGuard],
    loadComponent: () => import('./features/change-password/change-password.component').then((m) => m.ChangePasswordComponent)
  },
  {
    path: '',
    canActivate: [authGuard],
    loadComponent: () => import('./features/health/health.component').then((m) => m.HealthComponent)
  },
  {
    path: 'salud',
    canActivate: [authGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo'] },
    loadComponent: () => import('./features/health/health.component').then((m) => m.HealthComponent)
  },
  {
    path: 'usuarios',
    canActivate: [authGuard, roleGuard],
    data: { roles: ['dueño'] },
    loadComponent: () => import('./features/users/users.component').then((m) => m.UsersComponent)
  },
  {
    path: 'sedes',
    canActivate: [authGuard, roleGuard],
    data: { roles: ['dueño'] },
    loadComponent: () => import('./features/warehouses/warehouses.component').then((m) => m.WarehousesComponent)
  },
  {
    path: 'catalogo',
    canActivate: [authGuard],
    loadChildren: () => import('./features/catalog/catalog.routes').then((m) => m.CATALOG_ROUTES)
  },
  {
    path: 'inventario',
    canActivate: [authGuard],
    loadChildren: () => import('./features/inventory/inventory.routes').then((m) => m.INVENTORY_ROUTES)
  },
  {
    path: 'transferencias',
    canActivate: [authGuard],
    loadChildren: () => import('./features/transfers/transfers.routes').then((m) => m.TRANSFERS_ROUTES)
  },
  {
    path: 'alertas',
    canActivate: [authGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo'] },
    loadChildren: () => import('./features/alerts/alerts.routes').then((m) => m.ALERTS_ROUTES)
  },
  {
    path: '**',
    redirectTo: ''
  }
];
