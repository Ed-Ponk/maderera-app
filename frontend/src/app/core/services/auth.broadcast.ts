import { Injectable, NgZone, inject } from '@angular/core';
import { Observable, Subject } from 'rxjs';

export type AuthBroadcastEventType = 'LOGOUT' | 'SESSION_REVOKED';

export interface AuthBroadcastEvent {
  type: AuthBroadcastEventType;
}

@Injectable({
  providedIn: 'root'
})
export class AuthBroadcastService {
  private readonly ngZone = inject(NgZone);
  private channel: BroadcastChannel | null = null;
  private readonly events$ = new Subject<AuthBroadcastEvent>();

  constructor() {
    if (typeof window !== 'undefined' && 'BroadcastChannel' in window) {
      this.channel = new BroadcastChannel('maderera_auth');
      this.channel.onmessage = (event: MessageEvent<AuthBroadcastEvent>) => {
        if (event.data && (event.data.type === 'LOGOUT' || event.data.type === 'SESSION_REVOKED')) {
          this.ngZone.run(() => {
            this.events$.next(event.data);
          });
        }
      };
    }
  }

  // Notifica a las demás pestañas que deben cerrar sesión.
  // CRÍTICO: Nunca envía tokens ni datos de usuario por el canal.
  notifyLogout(): void {
    if (this.channel) {
      this.channel.postMessage({ type: 'LOGOUT' });
    }
  }

  notifySessionRevoked(): void {
    if (this.channel) {
      this.channel.postMessage({ type: 'SESSION_REVOKED' });
    }
  }

  onEvent(): Observable<AuthBroadcastEvent> {
    return this.events$.asObservable();
  }
}
