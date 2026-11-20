import { Component, OnInit, effect, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterModule } from '@angular/router';
import { KardexStore } from '../../state/kardex.store';
import { SelectedVariantPayload, VariantPickerModalComponent } from '../components/variant-picker-modal.component';
import { RevertModalComponent } from '../components/revert-modal.component';

@Component({
  selector: 'app-kardex-page',
  standalone: true,
  imports: [CommonModule, RouterModule, VariantPickerModalComponent, RevertModalComponent],
  providers: [KardexStore],
  template: `
    <div class="min-h-screen bg-gray-50 pb-20">
      <!-- Header -->
      <header class="sticky top-0 z-30 bg-white border-b border-gray-200 px-4 py-3 flex items-center justify-between shadow-sm">
        <div class="flex items-center gap-2">
          <a routerLink="/inventario/stock" class="p-1.5 -ml-1 text-gray-500 hover:text-gray-900 text-lg">←</a>
          <div>
            <h1 class="text-base font-black text-gray-900">Kardex de Movimientos</h1>
            <p class="text-xs text-gray-500">
              Sede: <span class="font-bold text-amber-900">{{ kardexStore.authStore.activeWarehouse()?.name ?? 'Sin sede' }}</span>
            </p>
          </div>
        </div>

        <button
          (click)="openPicker()"
          class="px-3 py-1.5 bg-amber-700 text-white text-xs font-bold rounded-xl hover:bg-amber-800 shadow-sm"
        >
          {{ kardexStore.selectedVariantId() ? 'Cambiar Madera' : 'Seleccionar Madera' }}
        </button>
      </header>

      <main class="p-4 max-w-2xl mx-auto space-y-4">
        <!-- Tarjeta de Variante Seleccionada -->
        @if (kardexStore.selectedVariantId()) {
          <div class="bg-white p-4 rounded-2xl border border-gray-200 shadow-sm flex items-center justify-between">
            <div>
              <span class="text-[10px] font-black uppercase tracking-wider text-amber-800 bg-amber-50 px-2 py-0.5 rounded-full">
                Madera Consultada
              </span>
              <h2 class="text-base font-black text-gray-900 mt-1">
                {{ kardexStore.selectedVariantName() ?? 'Madera' }}
              </h2>
              <div class="text-xs font-mono text-gray-500">
                {{ kardexStore.selectedCanonicalKey() ?? kardexStore.selectedVariantId() }}
              </div>
            </div>

            <button
              (click)="kardexStore.loadKardex()"
              class="p-2 text-gray-400 hover:text-gray-700 rounded-xl hover:bg-gray-100"
              title="Refrescar"
            >
              🔄
            </button>
          </div>
        } @else {
          <!-- Empty State Inicial -->
          <div class="bg-white border-2 border-dashed border-gray-200 rounded-2xl p-8 text-center space-y-3">
            <div class="text-4xl text-gray-300">📋</div>
            <h2 class="text-sm font-bold text-gray-800">Selecciona una madera para ver su Kardex</h2>
            <p class="text-xs text-gray-500 max-w-xs mx-auto">
              Visualiza las entradas, salidas, ajustes físicos y saldos resultantes en orden cronológico estricto.
            </p>
            <button
              (click)="openPicker()"
              class="px-4 py-2 bg-amber-800 text-white text-xs font-bold rounded-xl hover:bg-amber-900 shadow-sm"
            >
              Elegir del Catálogo
            </button>
          </div>
        }

        <!-- Estado de Carga / Error -->
        @if (kardexStore.status() === 'loading') {
          <div class="py-12 text-center text-xs text-gray-500 font-medium animate-pulse">
            Cargando historial de movimientos...
          </div>
        }

        @if (kardexStore.errorMessage()) {
          <div class="p-3 bg-red-50 border border-red-200 rounded-xl text-xs text-red-700 font-medium">
            {{ kardexStore.errorMessage() }}
          </div>
        }

        <!-- Historial de Movimientos -->
        @if (kardexStore.status() === 'success') {
          @if (kardexStore.entries().length === 0) {
            <div class="p-6 text-center text-xs text-gray-500 bg-white rounded-2xl border border-gray-100">
              No hay movimientos registrados para esta madera en esta sede.
            </div>
          } @else {
            <div class="space-y-3">
              @for (entry of kardexStore.entries(); track entry.seq) {
                <div class="bg-white p-3.5 rounded-2xl border border-gray-200 shadow-sm space-y-2">
                  <div class="flex items-start justify-between">
                    <div class="flex items-center gap-2">
                      <span
                        [class]="getMovementBadgeClass(entry.movement_type)"
                        class="text-[10px] font-black uppercase px-2 py-0.5 rounded-full"
                      >
                        {{ formatMovementType(entry.movement_type) }}
                      </span>
                      <span class="text-xs text-gray-500 font-mono">#{{ entry.seq }}</span>
                    </div>

                    <div class="text-right">
                      <div
                        class="text-sm font-black font-mono"
                        [class.text-emerald-700]="entry.quantity_delta > 0"
                        [class.text-rose-700]="entry.quantity_delta < 0"
                        [class.text-gray-700]="entry.quantity_delta === 0"
                      >
                        {{ entry.quantity_delta > 0 ? '+' : '' }}{{ entry.quantity_delta }} pz
                      </div>
                      <div class="text-[11px] text-gray-500">
                        Saldo: <span class="font-bold font-mono text-gray-800">{{ entry.resulting_stock }}</span> pz
                      </div>
                    </div>
                  </div>

                  <div class="pt-1.5 border-t border-gray-100 flex items-center justify-between text-xs text-gray-500">
                    <div>
                      <span class="font-medium text-gray-700">{{ entry.reason_code }}</span>
                      @if (entry.reference_text) {
                        <span class="ml-1.5 text-gray-400">Ref: {{ entry.reference_text }}</span>
                      }
                      @if (entry.observations) {
                        <div class="text-[11px] text-gray-400 italic mt-0.5">Obs: {{ entry.observations }}</div>
                      }
                    </div>

                    @if (kardexStore.canRevert() && isReversible(entry)) {
                      <button
                        (click)="openRevert(entry.document_id)"
                        class="px-2.5 py-1 text-[11px] font-bold text-rose-700 bg-rose-50 hover:bg-rose-100 rounded-lg transition-colors"
                      >
                        Revertir
                      </button>
                    }
                  </div>

                  <div class="text-[10px] text-gray-400">
                    Doc: <span class="font-mono">{{ entry.document_id }}</span> · {{ entry.created_at | date:'dd/MM/yyyy HH:mm' }}
                  </div>
                </div>
              }
            </div>
          }
        }
      </main>

      <!-- Modal de Selección de Variante -->
      @if (showPicker()) {
        <app-variant-picker-modal
          (pick)="onVariantPicked($event)"
          (close)="showPicker.set(false)"
        ></app-variant-picker-modal>
      }

      <!-- Modal de Reversión -->
      @if (revertingDocumentId()) {
        <app-revert-modal
          [documentId]="revertingDocumentId()!"
          [isSaving]="kardexStore.isReverting()"
          [errorMessage]="kardexStore.revertError()"
          (confirm)="onConfirmRevert($event)"
          (close)="revertingDocumentId.set(null)"
        ></app-revert-modal>
      }
    </div>
  `
})
export class KardexPageComponent implements OnInit {
  readonly kardexStore = inject(KardexStore);
  private readonly route = inject(ActivatedRoute);

  readonly showPicker = signal<boolean>(false);
  readonly revertingDocumentId = signal<string | null>(null);

  constructor() {
    effect(() => {
      const wh = this.kardexStore.authStore.activeWarehouse();
      if (wh && this.kardexStore.selectedVariantId()) {
        this.kardexStore.loadKardex();
      }
    }, { allowSignalWrites: true });
  }

  ngOnInit(): void {
    const variantId = this.route.snapshot.queryParamMap.get('variant_id');
    const name = this.route.snapshot.queryParamMap.get('name') ?? undefined;
    const key = this.route.snapshot.queryParamMap.get('key') ?? undefined;

    if (variantId) {
      this.kardexStore.selectVariant(variantId, name, key);
    }
  }

  openPicker(): void {
    this.showPicker.set(true);
  }

  onVariantPicked(payload: SelectedVariantPayload): void {
    this.kardexStore.selectVariant(payload.id, payload.name, payload.canonical_key);
    this.showPicker.set(false);
  }

  openRevert(documentId: string): void {
    this.revertingDocumentId.set(documentId);
  }

  onConfirmRevert(payload: { reasonCode: string; observations: string }): void {
    const docId = this.revertingDocumentId();
    if (docId) {
      this.kardexStore.revertDocument(docId, payload.reasonCode, payload.observations, () => {
        this.revertingDocumentId.set(null);
      });
    }
  }

  isReversible(entry: any): boolean {
    // Reversal movements themselves cannot be reverted
    return entry.movement_type !== 'reversal' && entry.document_type !== 'reversal';
  }

  formatMovementType(type: string): string {
    switch (type) {
      case 'ingress': return 'Ingreso';
      case 'exit': return 'Salida';
      case 'adjustment': return 'Ajuste';
      case 'reversal': return 'Reversión';
      default: return type;
    }
  }

  getMovementBadgeClass(type: string): string {
    switch (type) {
      case 'ingress': return 'bg-emerald-50 text-emerald-800 border border-emerald-200';
      case 'exit': return 'bg-rose-50 text-rose-800 border border-rose-200';
      case 'adjustment': return 'bg-amber-50 text-amber-800 border border-amber-200';
      case 'reversal': return 'bg-purple-50 text-purple-800 border border-purple-200';
      default: return 'bg-gray-50 text-gray-800 border border-gray-200';
    }
  }
}
