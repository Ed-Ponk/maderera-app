import { Routes } from '@angular/router';
import { authGuard } from '../../core/guards/auth.guard';
import { passwordChangeGuard } from '../../core/guards/password-change.guard';
import { roleGuard } from '../../core/guards/role.guard';

export const INVENTORY_ROUTES: Routes = [
  {
    path: '',
    redirectTo: 'stock',
    pathMatch: 'full'
  },
  {
    path: 'stock',
    loadComponent: () => import('./ui/stock/stock-page.component').then((m) => m.StockPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] }
  },
  {
    path: 'ingresos/nuevo',
    loadComponent: () => import('./ui/entry/entry-page.component').then((m) => m.EntryPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'encargado_almacen'] }
  },
  {
    path: 'salidas/nueva',
    loadComponent: () => import('./ui/exit/exit-page.component').then((m) => m.ExitPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] }
  },
  {
    path: 'ajustes/nuevo',
    loadComponent: () => import('./ui/adjustment/adjustment-page.component').then((m) => m.AdjustmentPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'encargado_almacen'] }
  },
  {
    path: 'cortes/nuevo',
    loadComponent: () => import('./ui/cut/cut-page.component').then((m) => m.CutPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'encargado_almacen'] }
  },
  {
    path: 'kardex',
    loadComponent: () => import('./ui/kardex/kardex-page.component').then((m) => m.KardexPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] }
  },
  {
    path: 'costos-pendientes',
    loadComponent: () => import('./ui/pending-costs/pending-costs-page.component').then((m) => m.PendingCostsPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo'] }
  },
  {
    path: 'aperturas/costos-pendientes',
    loadComponent: () => import('./ui/opening-pending-costs/opening-pending-costs-page.component').then((m) => m.OpeningPendingCostsPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo'] }
  },
  {
    path: 'carga-inicial',
    loadComponent: () => import('./ui/initial-import/initial-import-page.component').then((m) => m.InitialImportPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo'] }
  },
  {
    path: 'stock/no-regularizado',
    loadComponent: () => import('./ui/unregularized/unregularized-page.component').then((m) => m.UnregularizedPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo'] }
  }
];
