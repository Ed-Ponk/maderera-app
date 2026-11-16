import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { AuthStore } from '../state/auth.store';

export const authGuard: CanActivateFn = () => {
  const store = inject(AuthStore);
  const router = inject(Router);

  if (store.isInitializing()) {
    return true; // Esperar resolución de app initializer
  }

  if (!store.isAuthenticated()) {
    router.navigate(['/login']);
    return false;
  }

  if (store.mustChangePassword()) {
    router.navigate(['/cambiar-clave']);
    return false;
  }

  return true;
};
