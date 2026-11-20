import { Component, EventEmitter, Input, OnInit, Output, inject, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { CatalogService } from '../../../../core/services/catalog.service';
import { Product, Variant } from '../../../../core/models/catalog.models';
import { SelectedVariantPayload } from '../components/variant-picker-modal.component';

@Component({
  selector: 'app-quick-variant-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-sm">
      <div class="w-full max-w-md bg-white rounded-2xl p-5 shadow-2xl space-y-4 max-h-[90vh] overflow-y-auto">
        <div class="flex items-center justify-between border-b pb-2">
          <div>
            <h2 class="text-base font-bold text-gray-900">Nueva Medida / Retazo</h2>
            <p class="text-[11px] text-gray-500">Crea la variante en el catálogo para el corte</p>
          </div>
          <button (click)="close.emit()" class="text-gray-400 hover:text-gray-600 text-lg">✕</button>
        </div>

        @if (errorMessage()) {
          <div class="p-2.5 bg-red-50 border border-red-200 text-red-700 rounded-lg text-xs font-medium">
            {{ errorMessage() }}
          </div>
        }

        <div class="space-y-3 text-xs">
          <!-- Producto Base -->
          <div>
            <label class="block font-bold text-gray-700 mb-1">Producto / Especie:</label>
            @if (isLoadingProducts()) {
              <div class="text-gray-400">Cargando productos...</div>
            } @else {
              <select
                [(ngModel)]="selectedProductId"
                class="w-full p-2 bg-gray-50 border border-gray-300 rounded-lg font-medium"
              >
                @for (prod of products(); track prod.id) {
                  <option [value]="prod.id">{{ prod.name }}</option>
                }
              </select>
            }
          </div>

          <!-- Campos para Tablón -->
          @if (isTablon) {
            <div class="p-3 bg-amber-50 rounded-xl border border-amber-200 space-y-2">
              <span class="font-bold text-amber-900 block text-[11px] uppercase tracking-wide">
                Medidas de Tablón
              </span>

              <div class="grid grid-cols-2 gap-2">
                <div>
                  <label class="block text-gray-600 mb-0.5">Espesor (pulgadas):</label>
                  <input
                    type="number"
                    step="0.25"
                    min="0.25"
                    [(ngModel)]="tablonEspesor"
                    class="w-full p-2 bg-white border border-gray-300 rounded-lg font-bold"
                  />
                </div>
                <div>
                  <label class="block text-gray-600 mb-0.5">Ancho (pulgadas):</label>
                  <input
                    type="number"
                    step="0.5"
                    min="0.5"
                    [(ngModel)]="tablonAncho"
                    class="w-full p-2 bg-white border border-gray-300 rounded-lg font-bold"
                  />
                </div>
              </div>

              <div>
                <label class="block text-gray-600 mb-0.5">Largo del retazo (pies):</label>
                <input
                  type="number"
                  step="0.5"
                  min="0.5"
                  [(ngModel)]="tablonLargo"
                  class="w-full p-2 bg-white border border-gray-300 rounded-lg font-bold text-amber-900"
                />
              </div>

              <div>
                <label class="block text-gray-600 mb-0.5">Calidad:</label>
                <select [(ngModel)]="tablonCalidad" class="w-full p-2 bg-white border border-gray-300 rounded-lg">
                  <option value="comercial">Comercial</option>
                  <option value="selecta">Selecta</option>
                </select>
              </div>
            </div>
          } @else {
            <!-- Campos para Triplay -->
            <div class="p-3 bg-blue-50 rounded-xl border border-blue-200 space-y-2">
              <span class="font-bold text-blue-900 block text-[11px] uppercase tracking-wide">
                Medidas de Tablero Triplay
              </span>

              <div class="grid grid-cols-2 gap-2">
                <div>
                  <label class="block text-gray-600 mb-0.5">Ancho (metros):</label>
                  <input
                    type="number"
                    step="0.01"
                    min="0.1"
                    [(ngModel)]="triplayAncho"
                    class="w-full p-2 bg-white border border-gray-300 rounded-lg font-bold"
                  />
                </div>
                <div>
                  <label class="block text-gray-600 mb-0.5">Largo (metros):</label>
                  <input
                    type="number"
                    step="0.01"
                    min="0.1"
                    [(ngModel)]="triplayLargo"
                    class="w-full p-2 bg-white border border-gray-300 rounded-lg font-bold"
                  />
                </div>
              </div>

              <div>
                <label class="block text-gray-600 mb-0.5">Espesor (mm):</label>
                <input
                  type="number"
                  [(ngModel)]="triplayEspesorMm"
                  class="w-full p-2 bg-white border border-gray-300 rounded-lg font-bold"
                />
              </div>
            </div>
          }
        </div>

        <div class="flex items-center justify-end gap-2 pt-2 border-t">
          <button
            type="button"
            (click)="close.emit()"
            [disabled]="isSaving()"
            class="px-4 py-2 text-xs font-semibold text-gray-600 hover:bg-gray-100 rounded-xl"
          >
            Cancelar
          </button>
          <button
            type="button"
            (click)="saveVariant()"
            [disabled]="isSaving() || !canSave()"
            class="px-5 py-2 text-xs font-bold text-white bg-amber-800 hover:bg-amber-900 disabled:opacity-40 rounded-xl shadow"
          >
            @if (isSaving()) {
              Creando...
            } @else {
              Guardar y Usar
            }
          </button>
        </div>
      </div>
    </div>
  `
})
export class QuickVariantModalComponent implements OnInit {
  private readonly catalogService = inject(CatalogService);

  @Input() productTypeId = 'tablon';
  @Input() baseAttributes?: Record<string, any>;
  @Output() created = new EventEmitter<SelectedVariantPayload>();
  @Output() close = new EventEmitter<void>();

  readonly products = signal<Product[]>([]);
  readonly isLoadingProducts = signal<boolean>(false);
  readonly isSaving = signal<boolean>(false);
  readonly errorMessage = signal<string | null>(null);

  selectedProductId = '';

  // Tablon fields
  tablonEspesor = 2;
  tablonAncho = 8;
  tablonLargo = 4;
  tablonCalidad = 'comercial';

  // Triplay fields
  triplayAncho = 1.22;
  triplayLargo = 1.22;
  triplayEspesorMm = 18;

  get isTablon(): boolean {
    return this.productTypeId === 'tablon';
  }

  ngOnInit(): void {
    if (this.baseAttributes) {
      if (this.isTablon) {
        if (this.baseAttributes['espesor']) this.tablonEspesor = Number(this.baseAttributes['espesor']);
        if (this.baseAttributes['ancho']) this.tablonAncho = Number(this.baseAttributes['ancho']);
        if (this.baseAttributes['calidad']) this.tablonCalidad = String(this.baseAttributes['calidad']);
      } else {
        if (this.baseAttributes['ancho']) this.triplayAncho = Number(this.baseAttributes['ancho']);
        if (this.baseAttributes['espesor_mm']) this.triplayEspesorMm = Number(this.baseAttributes['espesor_mm']);
      }
    }

    this.isLoadingProducts.set(true);
    this.catalogService.listProducts(this.productTypeId).subscribe({
      next: (prods) => {
        this.products.set(prods);
        if (prods.length > 0) {
          this.selectedProductId = prods[0].id;
        }
        this.isLoadingProducts.set(false);
      },
      error: () => this.isLoadingProducts.set(false)
    });
  }

  canSave(): boolean {
    if (!this.selectedProductId) return false;
    if (this.isTablon) {
      return this.tablonEspesor > 0 && this.tablonAncho > 0 && this.tablonLargo > 0;
    }
    return this.triplayAncho > 0 && this.triplayLargo > 0 && this.triplayEspesorMm > 0;
  }

  saveVariant(): void {
    if (!this.canSave()) return;

    this.isSaving.set(true);
    this.errorMessage.set(null);

    let attrs: Record<string, any> = {};
    if (this.isTablon) {
      attrs = {
        especie: this.baseAttributes?.['especie'] || 'tornillo',
        calidad: this.tablonCalidad,
        espesor: this.tablonEspesor,
        ancho: this.tablonAncho,
        largo: this.tablonLargo
      };
    } else {
      attrs = {
        tipo: this.baseAttributes?.['tipo'] || 'fenolico',
        marca: this.baseAttributes?.['marca'] || 'Lupuna',
        espesor_mm: this.triplayEspesorMm,
        ancho: this.triplayAncho,
        largo: this.triplayLargo
      };
    }

    this.catalogService.createVariant({
      product_id: this.selectedProductId,
      attributes: attrs
    }).subscribe({
      next: (v: Variant) => {
        this.isSaving.set(false);
        const name = this.formatName(v);
        this.created.emit({
          id: v.id,
          name,
          canonical_key: v.canonical_key,
          sku: v.sku,
          attributes: v.attributes,
          product_type_id: v.product_type_id
        });
      },
      error: (err) => {
        this.isSaving.set(false);
        this.errorMessage.set(err?.error?.error?.message ?? 'Error al crear la variante');
      }
    });
  }

  formatName(v: Variant): string {
    if (!v.attributes) return v.canonical_key;
    const parts: string[] = [];
    if (v.attributes['especie']) parts.push(String(v.attributes['especie']));
    if (v.attributes['tipo']) parts.push(String(v.attributes['tipo']));
    if (v.attributes['espesor']) parts.push(`${v.attributes['espesor']}"`);
    if (v.attributes['ancho']) parts.push(`${v.attributes['ancho']}"`);
    if (v.attributes['largo']) parts.push(`${v.attributes['largo']}'`);
    if (v.attributes['espesor_mm']) parts.push(`${v.attributes['espesor_mm']}mm`);
    return parts.length > 0 ? parts.join(' ') : v.canonical_key;
  }
}
