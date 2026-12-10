import type { Mocked } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { of, throwError } from 'rxjs';
import { InitialImportStore } from './initial-import.store';
import { ImportsService } from '../data-access/imports.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';
import { ConfirmImportResult, ValidateImportResult } from '../data-access/inventory.models';

describe('InitialImportStore', () => {
  let store: InitialImportStore;
  let importsServiceMock: Mocked<Partial<ImportsService>>;
  let idempotencyServiceMock: Mocked<Partial<IdempotencyService>>;
  let authStore: AuthStore;

  const mockFile = new File(['data'], 'test.xlsx', {
    type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
  });

  const mockValidationSuccess: ValidateImportResult = {
    batch_id: 'b-100',
    status: 'vista_previa',
    file_name: 'test.xlsx',
    total_rows: 5,
    valid_rows: 5,
    error_rows: 0,
    summary: {
      total_rows: 5,
      valid_rows: 5,
      error_rows: 0,
      total_pieces: 100,
      total_volume_pt: '250.000',
      total_volume_m2: '0.0000',
      total_cost: '1500.0000'
    }
  };

  const mockValidationError: ValidateImportResult = {
    batch_id: 'b-101',
    status: 'fallido',
    file_name: 'test.xlsx',
    total_rows: 5,
    valid_rows: 3,
    error_rows: 2,
    errors: [
      {
        row_number: 4,
        raw_data: { codigo: 'INV' },
        error_code: 'variant_not_found',
        error_message: 'Variante INV no encontrada'
      }
    ]
  };

  const mockConfirmResult: ConfirmImportResult = {
    batch_id: 'b-100',
    document_id: 'doc-opening-1',
    total_lines: 5,
    created_at: '2026-11-20T10:00:00Z'
  };

  beforeEach(() => {
    importsServiceMock = {
      downloadTemplate: vi.fn().mockReturnValue(of(new Blob(['bytes']))),
      uploadBatch: vi.fn().mockReturnValue(of({ data: mockValidationSuccess })),
      confirmBatch: vi.fn().mockReturnValue(of({ data: mockConfirmResult }))
    };

    idempotencyServiceMock = {
      generateKey: vi.fn().mockReturnValue('idemp-import-1')
    };

    TestBed.configureTestingModule({
      providers: [
        InitialImportStore,
        AuthStore,
        { provide: ImportsService, useValue: importsServiceMock },
        { provide: IdempotencyService, useValue: idempotencyServiceMock }
      ]
    });

    store = TestBed.inject(InitialImportStore);
    authStore = TestBed.inject(AuthStore);

    authStore.setActiveWarehouse({
      id: 'wh-1',
      code: 'PAITA',
      name: 'Sede Paita',
      address: 'Paita',
      is_main: true,
      is_active: true
    });
  });

  it('valida que se seleccione un archivo antes de subir', () => {
    store.uploadAndValidate();
    expect(store.errorMessage()).toContain('Debe seleccionar un archivo');
    expect(importsServiceMock.uploadBatch).not.toHaveBeenCalled();
  });

  it('sube y valida exitosamente pasando al paso preview si error_rows es 0', () => {
    store.setSelectedFile(mockFile);
    store.uploadAndValidate();

    expect(importsServiceMock.uploadBatch).toHaveBeenCalledWith(mockFile, 'wh-1', expect.any(String));
    expect(store.validationResult()).toEqual(mockValidationSuccess);
    expect(store.step()).toBe('preview');
  });

  it('mantiene el paso en upload si hay filas con error para mostrar diagnóstico', () => {
    importsServiceMock.uploadBatch = vi.fn().mockReturnValue(of({ data: mockValidationError }));

    store.setSelectedFile(mockFile);
    store.uploadAndValidate();

    expect(store.step()).toBe('upload');
    expect(store.validationResult()?.error_rows).toBe(2);
    expect(store.validationResult()?.errors?.length).toBe(1);
  });

  it('confirma el lote con Idempotency-Key y avanza a success', () => {
    store.setSelectedFile(mockFile);
    store.uploadAndValidate();

    store.confirmImport();

    expect(idempotencyServiceMock.generateKey).toHaveBeenCalled();
    expect(importsServiceMock.confirmBatch).toHaveBeenCalledWith('b-100', 'idemp-import-1');
    expect(store.step()).toBe('success');
    expect(store.confirmResult()?.document_id).toBe('doc-opening-1');
  });

  it('reset reinicia el estado a upload', () => {
    store.setSelectedFile(mockFile);
    store.uploadAndValidate();
    expect(store.step()).toBe('preview');

    store.reset();
    expect(store.step()).toBe('upload');
    expect(store.selectedFile()).toBeNull();
    expect(store.validationResult()).toBeNull();
  });
});
