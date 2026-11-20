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
    // Validación de formato UUID (8-4-4-4-12)
    expect(key1).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i);
  });
});
