import { inject } from '@angular/core';
import { CanActivateFn, Router, ActivatedRouteSnapshot } from '@angular/router';
import { AuthStore } from '../state/auth.store';
import { UserRole } from '../models/auth.models';

export const roleGuard: CanActivateFn = (route: ActivatedRouteSnapshot) => {
  const store = inject(AuthStore);
  const router = inject(Router);

  const allowedRoles = (route.data['roles'] as UserRole[]) || [];
  const currentRole = store.role();

  if (!currentRole || !allowedRoles.includes(currentRole)) {
    router.navigate(['/']);
    return false;
  }

  return true;
};
