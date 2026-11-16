import { Routes } from '@angular/router';
import { CatalogListComponent } from './components/catalog-list/catalog-list.component';
import { authGuard } from '../../core/guards/auth.guard';
import { passwordChangeGuard } from '../../core/guards/password-change.guard';

export const CATALOG_ROUTES: Routes = [
  {
    path: '',
    component: CatalogListComponent,
    canActivate: [authGuard, passwordChangeGuard]
  }
];
