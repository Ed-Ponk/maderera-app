import type { Mock } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { InitialImportPageComponent } from './initial-import-page.component';
import { ImportsService } from '../../data-access/imports.service';
import { IdempotencyService } from '../../data-access/idempotency.service';
import { AuthStore } from '../../../../core/state/auth.store';
import { ValidateImportResult } from '../../data-access/inventory.models';

describe('InitialImportPageComponent', () => {
  let component: InitialImportPageComponent;
  let fixture: ComponentFixture<InitialImportPageComponent>;
  let authStore: AuthStore;
  let importsServiceMock: {
    downloadTemplate: Mock;
    uploadBatch: Mock;
    confirmBatch: Mock;
  };

  const mockValidationSuccess: ValidateImportResult = {
    batch_id: 'b-1',
    status: 'vista_previa',
    file_name: 'apertura.xlsx',
    total_rows: 10,
    valid_rows: 10,
    error_rows: 0,
    summary: {
      total_rows: 10,
      valid_rows: 10,
      error_rows: 0,
      total_pieces: 150,
      total_volume_pt: '300.000',
      total_volume_m2: '0.0000',
      total_cost: '2500.0000'
    }
  };

  beforeEach(() => {
    importsServiceMock = {
      downloadTemplate: vi.fn().mockReturnValue(of(new Blob(['bytes']))),
      uploadBatch: vi.fn().mockReturnValue(of({ data: mockValidationSuccess })),
      confirmBatch: vi.fn().mockReturnValue(of({
        data: {
          batch_id: 'b-1',
          document_id: 'doc-1',
          total_lines: 10,
          created_at: '2026-11-20T10:00:00Z'
        }
      }))
    };

    TestBed.configureTestingModule({
      imports: [InitialImportPageComponent],
      providers: [
        AuthStore,
        IdempotencyService,
        provideRouter([]),
        { provide: ImportsService, useValue: importsServiceMock }
      ]
    });

    fixture = TestBed.createComponent(InitialImportPageComponent);
    component = fixture.componentInstance;
    authStore = TestBed.inject(AuthStore);

    authStore.setSession('fake-token', {
      id: 'u1',
      email: 'owner@test.com',
      fullName: 'Owner Test',
      role: 'dueño',
      mustChangePassword: false,
      warehouses: ['wh-1']
    });

    authStore.setActiveWarehouse({
      id: 'wh-1',
      code: 'PAITA',
      name: 'Sede Paita',
      address: 'Paita',
      is_main: true,
      is_active: true
    });

    fixture.detectChanges();
  });

  it('debe crearse en paso upload', () => {
    expect(component).toBeTruthy();
    expect(component.store.step()).toBe('upload');
  });

  it('permite seleccionar un archivo y validarlo', () => {
    const file = new File(['content'], 'apertura.xlsx', {
      type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
    });
    component.store.setSelectedFile(file);
    component.store.uploadAndValidate();

    expect(importsServiceMock.uploadBatch).toHaveBeenCalled();
    expect(component.store.step()).toBe('preview');
  });
});
