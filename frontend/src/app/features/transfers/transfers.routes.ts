import { Routes } from '@angular/router';
import { authGuard } from '../../core/guards/auth.guard';
import { passwordChangeGuard } from '../../core/guards/password-change.guard';
import { roleGuard } from '../../core/guards/role.guard';

export const TRANSFERS_ROUTES: Routes = [
  {
    path: '',
    redirectTo: 'pendientes',
    pathMatch: 'full'
  },
  {
    path: 'pendientes',
    loadComponent: () =>
      import('./ui/pending-receipts/pending-receipts-page.component').then(
        (m) => m.PendingReceiptsPageComponent
      ),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'encargado_almacen', 'ventas'] }
  },
  {
    path: 'nueva',
    loadComponent: () =>
      import('./ui/transfer-create/transfer-create-page.component').then(
        (m) => m.TransferCreatePageComponent
      ),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    // Precision 2: Ventas queda explícitamente excluido de crear transferencias
    data: { roles: ['dueño', 'administrativo', 'encargado_almacen'] }
  },
  {
    path: 'recibir/:id',
    loadComponent: () =>
      import('./ui/receive/receive-page.component').then((m) => m.ReceivePageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo', 'encargado_almacen', 'ventas'] }
  }
];
