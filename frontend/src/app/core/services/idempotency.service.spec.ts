import { TestBed } from '@angular/core/testing';
import { IdempotencyService } from './idempotency.service';

describe('IdempotencyService', () => {
  let service: IdempotencyService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [IdempotencyService]
    });
    service = TestBed.inject(IdempotencyService);
  });

  it('debe generar una clave UUID v4 no vacía y única', () => {
    const key1 = service.generateKey();
    const key2 = service.generateKey();

    expect(key1).toBeTruthy();
    expect(key2).toBeTruthy();
    expect(key1).not.toBe(key2);
    expect(key1).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i);
  });

  it('debe mantener la misma clave en reintentos con getOrCreateKey y renovarla con renewKey', () => {
    const ctx = 'dispatch_transfer';
    const keyA1 = service.getOrCreateKey(ctx);
    const keyA2 = service.getOrCreateKey(ctx);
    expect(keyA1).toBe(keyA2);

    const renewed = service.renewKey(ctx);
    expect(renewed).not.toBe(keyA1);

    const keyA3 = service.getOrCreateKey(ctx);
    expect(keyA3).toBe(renewed);

    service.clearKey(ctx);
    const keyAfterClear = service.getOrCreateKey(ctx);
    expect(keyAfterClear).not.toBe(renewed);
  });
});
