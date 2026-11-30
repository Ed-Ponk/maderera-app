import { Routes } from '@angular/router';
import { roleGuard } from '../../core/guards/role.guard';

export const ALERTS_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () => import('./ui/alerts-page.component').then((m) => m.AlertsPageComponent),
    canActivate: [roleGuard],
    data: { roles: ['dueño', 'administrativo'] }
  }
];
