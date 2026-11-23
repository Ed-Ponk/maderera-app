import { Injectable, inject, signal } from '@angular/core';
import { ImportsService } from '../data-access/imports.service';
import { IdempotencyService } from '../data-access/idempotency.service';
import { AuthStore } from '../../../core/state/auth.store';
import { ConfirmImportResult, ValidateImportResult } from '../data-access/inventory.models';

@Injectable()
export class InitialImportStore {
  private readonly importsService = inject(ImportsService);
  private readonly idempotencyService = inject(IdempotencyService);
  readonly authStore = inject(AuthStore);

  readonly step = signal<'upload' | 'preview' | 'success'>('upload');
  readonly selectedFile = signal<File | null>(null);
  readonly businessDate = signal<string>(new Date().toISOString().substring(0, 10));

  readonly status = signal<'idle' | 'uploading' | 'confirming' | 'success' | 'error'>('idle');
  readonly errorMessage = signal<string | null>(null);
  readonly isDownloadingTemplate = signal<boolean>(false);

  readonly validationResult = signal<ValidateImportResult | null>(null);
  readonly confirmResult = signal<ConfirmImportResult | null>(null);

  setSelectedFile(file: File | null): void {
    this.selectedFile.set(file);
    this.errorMessage.set(null);
  }

  setBusinessDate(date: string): void {
    this.businessDate.set(date);
  }

  downloadTemplate(): void {
    this.isDownloadingTemplate.set(true);
    this.importsService.downloadTemplate().subscribe({
      next: (blob) => {
        this.isDownloadingTemplate.set(false);
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = 'plantilla_apertura_inventario.xlsx';
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        window.URL.revokeObjectURL(url);
      },
      error: (err) => {
        this.isDownloadingTemplate.set(false);
        this.errorMessage.set(err?.error?.error?.message ?? 'Error al descargar la plantilla.');
      }
    });
  }

  uploadAndValidate(): void {
    const file = this.selectedFile();
    if (!file) {
      this.errorMessage.set('Debe seleccionar un archivo Excel (.xlsx) o CSV.');
      return;
    }

    const wh = this.authStore.activeWarehouse();
    if (!wh) {
      this.errorMessage.set('Debe seleccionar una sede activa para realizar la importación.');
      return;
    }

    this.status.set('uploading');
    this.errorMessage.set(null);

    this.importsService.uploadBatch(file, wh.id, this.businessDate()).subscribe({
      next: (res) => {
        const valRes = res.data;
        this.validationResult.set(valRes);
        this.status.set('idle');

        if (valRes.status === 'vista_previa' && (valRes.error_rows ?? 0) === 0) {
          this.step.set('preview');
        } else {
          this.step.set('upload'); // Se mantiene en upload para mostrar el diagnóstico de errores
        }
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error al subir y validar el archivo.');
      }
    });
  }

  confirmImport(onSuccess?: () => void): void {
    const valRes = this.validationResult();
    if (!valRes?.batch_id) {
      this.errorMessage.set('No hay un lote validado listo para confirmar.');
      return;
    }

    this.status.set('confirming');
    this.errorMessage.set(null);

    const idempotencyKey = this.idempotencyService.generateKey();

    this.importsService.confirmBatch(valRes.batch_id, idempotencyKey).subscribe({
      next: (res) => {
        this.confirmResult.set(res.data);
        this.status.set('success');
        this.step.set('success');
        if (onSuccess) onSuccess();
      },
      error: (err) => {
        this.status.set('error');
        this.errorMessage.set(err?.error?.error?.message ?? 'Error al confirmar la importación.');
      }
    });
  }

  reset(): void {
    this.step.set('upload');
    this.selectedFile.set(null);
    this.validationResult.set(null);
    this.confirmResult.set(null);
    this.status.set('idle');
    this.errorMessage.set(null);
  }
}
