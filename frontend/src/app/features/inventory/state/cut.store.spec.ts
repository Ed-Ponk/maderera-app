import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of } from 'rxjs';
import { Router } from '@angular/router';
import { CutStore, calculateTablonPT, calculateTriplayAreaM2 } from './cut.store';
import { InventoryService } from '../data-access/inventory.service';
import { AuthStore } from '../../../core/state/auth.store';
import { IdempotencyService } from '../../../core/services/idempotency.service';
import { SelectedVariantPayload } from '../ui/components/variant-picker-modal.component';

describe('CutStore', () => {
  let store: CutStore;
  let inventoryServiceMock: Mocked<Partial<InventoryService>>;
  let authStore: AuthStore;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let routerMock: Mocked<Partial<Router>>;

  const mockTablonMadre: SelectedVariantPayload = {
    id: 'var-madre-1',
    name: 'Tablón Tornillo 2x8x10',
    canonical_key: 'tablon:tornillo:2:8:10',
    product_type_id: 'tablon',
    attributes: {
      especie: 'tornillo',
      espesor: 2,
      ancho: 8,
      largo: 10
    } // PT = (2 * 8 * 10) / 12 = 13.3333...
  };

  const mockRetazoTablon: SelectedVariantPayload = {
    id: 'var-retazo-1',
    name: 'Tablón Tornillo 2x8x5',
    canonical_key: 'tablon:tornillo:2:8:5',
    product_type_id: 'tablon',
    attributes: {
      especie: 'tornillo',
      espesor: 2,
      ancho: 8,
      largo: 5
    } // PT = (2 * 8 * 5) / 12 = 6.6666...
  };

  const mockTriplayMadre: SelectedVariantPayload = {
    id: 'var-triplay-1',
    name: 'Triplay Fenólico 18mm 4x8',
    canonical_key: 'triplay:fenolico:18:4:8',
    product_type_id: 'triplay',
    attributes: {
      espesor_mm: 18,
      ancho: 1.22,
      largo: 2.44
    } // Area = 1.22 * 2.44 = 2.9768 m²
  };

  const mockRetazoTriplay: SelectedVariantPayload = {
    id: 'var-triplay-retazo',
    name: 'Triplay Fenólico 18mm 2x4',
    canonical_key: 'triplay:fenolico:18:2:4',
    product_type_id: 'triplay',
    attributes: {
      espesor_mm: 18,
      ancho: 1.22,
      largo: 1.22
    } // Area = 1.4884 m²
  };

  beforeEach(() => {
    inventoryServiceMock = {
      getStock: vi.fn().mockReturnValue(of([
        {
          variant_id: 'var-madre-1',
          warehouse_id: 'wh-paita',
          current_stock: 5,
          updated_at: '2026-11-20T00:00:00Z'
        },
        {
          variant_id: 'var-triplay-1',
          warehouse_id: 'wh-paita',
          current_stock: 10,
          updated_at: '2026-11-20T00:00:00Z'
        }
      ])),
      registerCut: vi.fn().mockReturnValue(of({
        cut_id: 'cut-123',
        document_number: 'CUT-0001',
        dispatched_stock: 1,
        entries_count: 2
      }))
    };

    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('mock-uuid'),
      getOrCreateKey: vi.fn().mockReturnValue('mock-idemp-key'),
      renewKey: vi.fn().mockReturnValue('mock-renewed-key')
    };

    routerMock = {
      navigate: vi.fn()
    };

    TestBed.configureTestingModule({
      providers: [
        CutStore,
        AuthStore,
        { provide: InventoryService, useValue: inventoryServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock },
        { provide: Router, useValue: routerMock }
      ]
    });

    store = TestBed.inject(CutStore);
    authStore = TestBed.inject(AuthStore);

    authStore.setActiveWarehouse({
      id: 'wh-paita',
      name: 'Sede Paita',
      code: 'PAI',
      address: 'Paita',
      is_main: true,
      is_active: true
    });
  });

  describe('Cálculos Matemáticos Puros', () => {
    it('debe calcular correctamente el volumen en pie tablar para tablón', () => {
      const pt = calculateTablonPT({ espesor: 2, ancho: 8, largo: 10 });
      expect(pt).toBeCloseTo(13.3333, 4);
    });

    it('debe calcular correctamente el área en m² para triplay', () => {
      const area = calculateTriplayAreaM2({ ancho: 1.22, largo: 2.44 });
      expect(area).toBeCloseTo(2.9768, 4);
    });
  });

  describe('Control de Balance y Detección de Merma/Exceso en Tablones', () => {
    it('debe marcar corte exacto cuando 2 retazos de 5 pies suman exactamente 1 pieza madre de 10 pies', () => {
      store.selectOriginalVariant(mockTablonMadre);
      expect(store.originalStock()).toBe(5);
      expect(store.isTablon()).toBe(true);

      // Agregar 2 retazos de 5 pies
      store.addPiece(mockRetazoTablon, 2);

      expect(store.isExact()).toBe(true);
      expect(store.isExceeded()).toBe(false);
      expect(store.hasWaste()).toBe(false);
      expect(store.canSubmit()).toBe(true);
    });

    it('debe bloquear el corte con isExceeded = true si los retazos superan la pieza madre', () => {
      store.selectOriginalVariant(mockTablonMadre);
      // Agregar 3 retazos de 5 pies (15 pies > 10 pies)
      store.addPiece(mockRetazoTablon, 3);

      expect(store.isExceeded()).toBe(true);
      expect(store.canSubmit()).toBe(false);
    });

    it('debe exigir motivo y observación obligatoria si hay merma', () => {
      store.selectOriginalVariant(mockTablonMadre);
      // Solo 1 retazo de 5 pies (sobra merma de 5 pies = 6.6667 PT)
      store.addPiece(mockRetazoTablon, 1);

      expect(store.hasWaste()).toBe(true);
      expect(store.isExact()).toBe(false);
      expect(store.isExceeded()).toBe(false);

      // Sin observación de merma -> no puede enviar
      expect(store.canSubmit()).toBe(false);

      // Con observación vacía -> no puede enviar
      store.setWasteObservation('   ');
      expect(store.canSubmit()).toBe(false);

      // Con observación documentada -> puede enviar
      store.setWasteObservation('Punta con nudo no comercial descartada');
      expect(store.canSubmit()).toBe(true);
    });
  });

  describe('Control de Balance en Triplay', () => {
    it('debe calcular área de corte en m² y detectar merma', () => {
      store.selectOriginalVariant(mockTriplayMadre);
      expect(store.isTriplay()).toBe(true);
      expect(store.unitLabel()).toBe('m²');

      // 1 retazo de mitad de plancha
      store.addPiece(mockRetazoTriplay, 1);
      expect(store.hasWaste()).toBe(true);
      expect(store.canSubmit()).toBe(false);

      store.setWasteObservation('Corte longitudinal a pedido de cliente');
      expect(store.canSubmit()).toBe(true);
    });
  });

  describe('Envío e Idempotencia', () => {
    it('debe enviar el corte atómico con idempotencia y navegar al stock', () => {
      store.selectOriginalVariant(mockTablonMadre);
      store.addPiece(mockRetazoTablon, 2); // Corte exacto

      store.submitCut();

      expect(inventoryServiceMock.registerCut).toHaveBeenCalledWith(
        {
          warehouse_id: 'wh-paita',
          original_variant_id: 'var-madre-1',
          pieces: [{ variant_id: 'var-retazo-1', quantity: 2 }],
          waste_reason_code: undefined,
          waste_observation: undefined,
          observations: undefined
        },
        'mock-idemp-key'
      );
      expect(idempotencyServiceMock.renewKey).toHaveBeenCalledWith('register_cut');
      expect(store.isSuccess()).toBe(true);
    });
  });
});
