import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { InitialImportStore } from '../../state/initial-import.store';

@Component({
  selector: 'app-initial-import-page',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  providers: [InitialImportStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Header Mobile-First -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Carga Inicial de Inventario</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ store.authStore.activeWarehouse()?.name ?? 'Sin sede activa' }}</span>
            </p>
          </div>
        </div>

        <button
          (click)="store.reset()"
          class="p-2 text-gray-400 hover:text-gray-700 rounded-xl hover:bg-gray-100"
          title="Reiniciar carga"
        >
          🔄
        </button>
      </header>

      <main class="p-4 max-w-xl mx-auto space-y-4">
        <!-- Error global -->
        @if (store.errorMessage()) {
          <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
            {{ store.errorMessage() }}
          </div>
        }

        <!-- PASO 1: SUBIR Y VALIDAR -->
        @if (store.step() === 'upload') {
          <!-- Tarjeta 1: Plantilla Oficial -->
          <div class="bg-white p-4 rounded-2xl border border-gray-200 shadow-sm space-y-3">
            <div class="flex items-start justify-between">
              <div>
                <h2 class="text-sm font-bold text-gray-900">1. Descargar Plantilla Oficial</h2>
                <p class="text-xs text-gray-500 mt-0.5">
                  Usa el formato estandarizado con columnas: Código/SKU, Cantidad (piezas) y Costo Unitario (opcional).
                </p>
              </div>
              <span class="text-2xl">📋</span>
            </div>

            <button
              type="button"
              (click)="store.downloadTemplate()"
              [disabled]="store.isDownloadingTemplate()"
              class="w-full py-2.5 px-4 bg-amber-50 border border-amber-200 text-amber-900 text-xs font-bold rounded-xl hover:bg-amber-100 flex items-center justify-center gap-2 transition-colors disabled:opacity-50"
            >
              <span>📥</span>
              {{ store.isDownloadingTemplate() ? 'Descargando plantilla...' : 'Descargar Plantilla Excel (.xlsx)' }}
            </button>
          </div>

          <!-- Tarjeta 2: Formulario de Subida -->
          <div class="bg-white p-4 rounded-2xl border border-gray-200 shadow-sm space-y-3">
            <h2 class="text-sm font-bold text-gray-900">2. Cargar Archivo de Inventario Inicial</h2>

            <!-- Fecha Contable -->
            <div>
              <label for="business-date" class="block text-xs font-bold text-gray-700 mb-1">
                Fecha Contable de Apertura *
              </label>
              <input
                id="business-date"
                type="date"
                [ngModel]="store.businessDate()"
                (ngModelChange)="store.setBusinessDate($event)"
                class="w-full px-3 py-2 text-sm bg-gray-50 rounded-xl border border-gray-200 focus:outline-none focus:ring-2 focus:ring-amber-600 focus:bg-white"
              />
            </div>

            <!-- Selector de Archivo -->
            <div>
              <label class="block text-xs font-bold text-gray-700 mb-1">
                Archivo (.xlsx, .csv) *
              </label>
              <div class="border-2 border-dashed border-gray-300 rounded-xl p-4 text-center hover:bg-gray-50 transition-colors">
                <input
                  type="file"
                  id="import-file"
                  accept=".xlsx, .xls, .csv"
                  (change)="onFileSelected($event)"
                  class="hidden"
                />
                <label for="import-file" class="cursor-pointer space-y-1 block">
                  <div class="text-2xl">📁</div>
                  <div class="text-xs font-bold text-gray-700">
                    {{ store.selectedFile() ? store.selectedFile()?.name : 'Toca para seleccionar archivo' }}
                  </div>
                  <div class="text-[11px] text-gray-400">
                    {{ store.selectedFile() ? ((store.selectedFile()?.size ?? 0) / 1024 | number:'1.1-1') + ' KB' : 'Formatos soportados: Excel (.xlsx) o CSV' }}
                  </div>
                </label>
              </div>
            </div>

            <button
              type="button"
              (click)="store.uploadAndValidate()"
              [disabled]="!store.selectedFile() || store.status() === 'uploading'"
              class="w-full py-3 bg-gray-900 text-white text-xs font-bold rounded-xl hover:bg-black disabled:opacity-40 transition-colors shadow-sm"
            >
              {{ store.status() === 'uploading' ? 'Validando contenido...' : 'Validar y Continuar →' }}
            </button>
          </div>

          <!-- Diagnóstico de Errores por Fila -->
          @if (store.validationResult() && (store.validationResult()?.error_rows ?? 0) > 0) {
            <div class="bg-rose-50 border border-rose-200 p-4 rounded-2xl space-y-3">
              <div class="flex items-start gap-2">
                <span class="text-xl text-rose-600">⚠️</span>
                <div>
                  <h3 class="text-xs font-bold text-rose-900">
                    Se encontraron {{ store.validationResult()?.error_rows }} errores en el archivo
                  </h3>
                  <p class="text-[11px] text-rose-800">
                    Corrige los datos indicados en la plantilla antes de volver a subir el archivo.
                  </p>
                </div>
              </div>

              <!-- Resumen de Conteos -->
              <div class="grid grid-cols-3 gap-2 text-center text-xs">
                <div class="bg-white p-2 rounded-lg border border-rose-100">
                  <div class="text-gray-400 text-[10px]">Filas Total</div>
                  <div class="font-bold text-gray-800">{{ store.validationResult()?.total_rows }}</div>
                </div>
                <div class="bg-white p-2 rounded-lg border border-rose-100">
                  <div class="text-gray-400 text-[10px]">Válidas</div>
                  <div class="font-bold text-emerald-600">{{ store.validationResult()?.valid_rows }}</div>
                </div>
                <div class="bg-white p-2 rounded-lg border border-rose-100">
                  <div class="text-gray-400 text-[10px]">Errores</div>
                  <div class="font-bold text-rose-600">{{ store.validationResult()?.error_rows }}</div>
                </div>
              </div>

              <!-- Lista Detallada de Errores -->
              <div class="space-y-2 max-h-60 overflow-y-auto">
                @for (err of store.validationResult()?.errors; track $index) {
                  <div class="bg-white p-2.5 rounded-xl border border-rose-200 text-xs space-y-1">
                    <div class="flex justify-between items-center">
                      <span class="font-black text-rose-900">Fila {{ err.row_number }}</span>
                      <span class="text-[10px] font-mono text-gray-400">{{ err.error_code }}</span>
                    </div>
                    <div class="text-rose-800 font-medium">
                      {{ err.error_message }}
                    </div>
                    @if (err.raw_data) {
                      <div class="text-[10px] text-gray-500 font-mono bg-gray-50 p-1.5 rounded">
                        {{ formatRawData(err.raw_data) }}
                      </div>
                    }
                  </div>
                }
              </div>
            </div>
          }
        }

        <!-- PASO 2: VISTA PREVIA Y CONFIRMACIÓN -->
        @if (store.step() === 'preview') {
          <div class="bg-white p-4 rounded-2xl border border-gray-200 shadow-sm space-y-4">
            <div class="border-b border-gray-100 pb-2">
              <h2 class="text-sm font-bold text-gray-900">Vista Previa de Importación</h2>
              <p class="text-xs text-gray-500">
                Archivo validado correctamente. Revisa el resumen contable antes de confirmar.
              </p>
            </div>

            <!-- Resumen de Métricas -->
            <div class="grid grid-cols-2 gap-2 text-xs">
              <div class="p-3 bg-gray-50 rounded-xl border border-gray-100">
                <div class="text-gray-400 text-[11px]">Total Filas Válidas</div>
                <div class="text-base font-black text-gray-900">
                  {{ store.validationResult()?.valid_rows ?? store.validationResult()?.total_rows }}
                </div>
              </div>

              <div class="p-3 bg-gray-50 rounded-xl border border-gray-100">
                <div class="text-gray-400 text-[11px]">Total Piezas</div>
                <div class="text-base font-black text-emerald-700">
                  {{ store.validationResult()?.summary?.total_pieces ?? 0 }}
                </div>
              </div>

              <div class="p-3 bg-gray-50 rounded-xl border border-gray-100">
                <div class="text-gray-400 text-[11px]">Volumen Madera (PT)</div>
                <div class="text-sm font-bold text-amber-900 font-mono">
                  {{ store.validationResult()?.summary?.total_volume_pt ?? '0.000' }}
                </div>
              </div>

              <div class="p-3 bg-gray-50 rounded-xl border border-gray-100">
                <div class="text-gray-400 text-[11px]">Área Triplay (m²)</div>
                <div class="text-sm font-bold text-blue-900 font-mono">
                  {{ store.validationResult()?.summary?.total_volume_m2 ?? '0.0000' }}
                </div>
              </div>
            </div>

            <!-- Costo Total Estimado si aplica -->
            @if (store.validationResult()?.summary?.total_cost) {
              <div class="p-3 bg-emerald-50 border border-emerald-100 rounded-xl flex items-center justify-between">
                <span class="text-xs font-bold text-emerald-900">Valorización Estimada (S/.):</span>
                <span class="text-sm font-black text-emerald-800 font-mono">
                  S/. {{ store.validationResult()?.summary?.total_cost }}
                </span>
              </div>
            }

            <div class="bg-amber-50 border border-amber-200 p-3 rounded-xl text-xs text-amber-900 space-y-1">
              <div class="font-bold">⚠️ Nota Operativa Importante</div>
              <p class="text-amber-800 text-[11px]">
                Al confirmar, se registrará el documento de apertura oficial para la sede. Si algunas partidas no incluyeron costo unitario en la plantilla, quedarán pendientes de costeo en la vista <strong>Aperturas sin costo</strong>.
              </p>
            </div>

            <div class="space-y-2 pt-2">
              <button
                type="button"
                (click)="store.confirmImport()"
                [disabled]="store.status() === 'confirming'"
                class="w-full py-3 bg-emerald-700 text-white text-xs font-bold rounded-xl hover:bg-emerald-800 disabled:opacity-40 shadow-sm transition-colors"
              >
                {{ store.status() === 'confirming' ? 'Confirmando e Importando...' : '✓ Confirmar e Importar Inventario Inicial' }}
              </button>

              <button
                type="button"
                (click)="store.reset()"
                [disabled]="store.status() === 'confirming'"
                class="w-full py-2.5 text-xs text-gray-500 hover:text-gray-800 font-medium"
              >
                ← Volver a seleccionar archivo
              </button>
            </div>
          </div>
        }

        <!-- PASO 3: ÉXITO -->
        @if (store.step() === 'success') {
          <div class="bg-white p-6 rounded-2xl border border-emerald-200 shadow-sm text-center space-y-4">
            <div class="text-4xl text-emerald-600">✓</div>
            <div class="space-y-1">
              <h2 class="text-base font-black text-gray-900">¡Apertura Registrada Exitosamente!</h2>
              <p class="text-xs text-gray-500">
                El inventario inicial fue incorporado al almacén y al kardex de la sede.
              </p>
            </div>

            <div class="p-3 bg-gray-50 rounded-xl border border-gray-100 text-xs text-left space-y-1.5 font-mono">
              <div class="flex justify-between">
                <span class="text-gray-400">Documento:</span>
                <span class="text-gray-800 font-bold">{{ store.confirmResult()?.document_id }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-gray-400">Líneas registradas:</span>
                <span class="text-emerald-700 font-bold">{{ store.confirmResult()?.total_lines }} partidas</span>
              </div>
              <div class="flex justify-between">
                <span class="text-gray-400">Fecha/Hora:</span>
                <span class="text-gray-700">{{ store.confirmResult()?.created_at | date:'dd/MM/yyyy HH:mm' }}</span>
              </div>
            </div>

            <div class="space-y-2 pt-2">
              <a
                routerLink="/inventario/stock"
                class="block w-full py-3 bg-gray-900 text-white text-xs font-bold rounded-xl hover:bg-black text-center shadow-sm"
              >
                Ver Existencias en Almacén
              </a>

              <a
                routerLink="/inventario/aperturas/costos-pendientes"
                class="block w-full py-2.5 bg-amber-50 text-amber-900 border border-amber-200 text-xs font-bold rounded-xl hover:bg-amber-100 text-center"
              >
                Revisar Aperturas sin Costo →
              </a>

              <button
                type="button"
                (click)="store.reset()"
                class="w-full py-2 text-xs text-gray-500 hover:text-gray-800"
              >
                Cargar otro lote de apertura
              </button>
            </div>
          </div>
        }
      </main>
    </div>
  `
})
export class InitialImportPageComponent {
  readonly store = inject(InitialImportStore);

  onFileSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    if (input.files && input.files.length > 0) {
      this.store.setSelectedFile(input.files[0]);
    }
  }

  formatRawData(data: Record<string, any>): string {
    return Object.entries(data)
      .map(([k, v]) => `${k}: ${v}`)
      .join(' | ');
  }
}
