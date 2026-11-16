import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';
import { AuthStore } from '../state/auth.store';

export const passwordChangeGuard: CanActivateFn = () => {
  const store = inject(AuthStore);
  const router = inject(Router);

  if (!store.isAuthenticated()) {
    router.navigate(['/login']);
    return false;
  }

  // Si no debe cambiar la contraseña, redirige al inicio
  if (!store.mustChangePassword()) {
    router.navigate(['/']);
    return false;
  }

  return true;
};
