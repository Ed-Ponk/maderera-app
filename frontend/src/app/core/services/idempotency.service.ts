import { Injectable } from '@angular/core';

@Injectable({
  providedIn: 'root'
})
export class IdempotencyService {
  private readonly keys = new Map<string, string>();

  generateKey(): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
      return crypto.randomUUID();
    }
    // Fallback estándar RFC4122 v4
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
      const r = (Math.random() * 16) | 0;
      const v = c === 'x' ? r : (r & 0x3) | 0x8;
      return v.toString(16);
    });
  }

  getOrCreateKey(context: string, _payload?: unknown): string {
    let key = this.keys.get(context);
    if (!key) {
      key = this.generateKey();
      this.keys.set(context, key);
    }
    return key;
  }

  renewKey(context: string): string {
    const key = this.generateKey();
    this.keys.set(context, key);
    return key;
  }

  clearKey(context: string): void {
    this.keys.delete(context);
  }
}
