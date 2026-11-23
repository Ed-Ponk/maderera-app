import { Routes } from '@angular/router';
import { authGuard } from '../../core/guards/auth.guard';
import { passwordChangeGuard } from '../../core/guards/password-change.guard';
import { roleGuard } from '../../core/guards/role.guard';

export const ALERTS_ROUTES: Routes = [
  {
    path: '',
    loadComponent: () => import('./ui/alerts-page.component').then((m) => m.AlertsPageComponent),
    canActivate: [authGuard, passwordChangeGuard, roleGuard],
    data: { roles: ['dueño', 'administrativo'] }
  }
];
