import { inject } from '@angular/core';
import { firstValueFrom, of } from 'rxjs';
import { catchError } from 'rxjs/operators';
import { AuthService } from '../services/auth.service';
import { AuthStore } from '../state/auth.store';

export function initializeApp(): () => Promise<void> {
  const authService = inject(AuthService);
  const store = inject(AuthStore);

  return async (): Promise<void> => {
    store.setInitializing(true);
    try {
      // Intento silencioso de restauración de sesión con cookie HTTP-Only rotativa
      await firstValueFrom(
        authService.refreshToken().pipe(
          catchError(() => of(null))
        )
      );

      // Si restauró sesión, hidratar sedes autorizadas
      if (store.isAuthenticated()) {
        await firstValueFrom(
          authService.loadMyWarehouses().pipe(
            catchError(() => of([]))
          )
        );
      }
    } finally {
      store.setInitializing(false);
    }
  };
}
