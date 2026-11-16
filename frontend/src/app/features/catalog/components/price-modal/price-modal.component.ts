import { Component, EventEmitter, Input, OnInit, Output, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormBuilder, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { PriceUnit, Variant } from '../../../../core/models/catalog.models';
import { Warehouse } from '../../../../core/models/warehouse.models';
import { CatalogService } from '../../../../core/services/catalog.service';

@Component({
  selector: 'app-price-modal',
  standalone: true,
  imports: [CommonModule, ReactiveFormsModule],
  template: `
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
      <div class="w-full max-w-sm rounded-2xl bg-white shadow-xl overflow-hidden flex flex-col">
        <!-- Header -->
        <div class="flex items-center justify-between border-b border-gray-100 px-6 py-4">
          <div>
            <h2 class="text-base font-bold text-gray-900">Fijar Precio de Venta</h2>
            <p class="text-xs text-gray-500 font-mono">{{ variant.sku }}</p>
          </div>
          <button (click)="close.emit()" class="text-gray-400 hover:text-gray-600 text-2xl leading-none">
            &times;
          </button>
        </div>

        <!-- Form -->
        <form [formGroup]="form" (ngSubmit)="onSubmit()" class="p-6 space-y-4">
          <!-- Sede -->
          <div>
            <label class="block text-xs font-semibold uppercase tracking-wider text-gray-600 mb-1">
              Sede Operativa *
            </label>
            <select formControlName="warehouse_id" (change)="onWarehouseChange()"
              class="w-full rounded-xl border border-gray-300 px-4 py-2.5 text-sm focus:border-amber-600 focus:outline-none">
              @for (wh of warehouses; track wh.id) {
                <option [value]="wh.id">{{ wh.name }} ({{ wh.code }})</option>
              }
            </select>
          </div>

          <!-- Precio -->
          <div>
            <label class="block text-xs font-semibold uppercase tracking-wider text-gray-600 mb-1">
              Precio en Soles (PEN) *
            </label>
            <div class="relative">
              <span class="absolute inset-y-0 left-0 pl-3.5 flex items-center pointer-events-none text-gray-400 font-bold text-sm">
                S/
              </span>
              <input type="number" step="0.01" min="0.01" formControlName="price" placeholder="0.00"
                class="w-full pl-9 pr-24 rounded-xl border border-gray-300 py-2.5 text-sm font-semibold text-gray-900 focus:border-amber-600 focus:outline-none" />
              <span class="absolute inset-y-0 right-0 pr-3.5 flex items-center pointer-events-none text-xs text-gray-400 font-medium">
                / {{ unitLabel }}
              </span>
            </div>
            <p class="mt-1 text-xs text-gray-400">
              Unidad canónica: {{ unitLabel }}.
            </p>
          </div>

          @if (errorMessage) {
            <div class="rounded-xl bg-red-50 p-3 text-xs font-medium text-red-700 border border-red-200">
              {{ errorMessage }}
            </div>
          }

          <!-- Botones -->
          <div class="pt-4 flex justify-end gap-3 border-t border-gray-100">
            <button type="button" (click)="close.emit()" [disabled]="submitting"
              class="px-5 py-2.5 rounded-xl border border-gray-300 text-sm font-semibold text-gray-700 hover:bg-gray-50">
              Cancelar
            </button>
            <button type="submit" [disabled]="form.invalid || submitting"
              class="px-5 py-2.5 rounded-xl bg-amber-700 text-sm font-semibold text-white hover:bg-amber-800 disabled:opacity-50">
              {{ submitting ? 'Guardando...' : 'Guardar Precio' }}
            </button>
          </div>
        </form>
      </div>
    </div>
  `
})
export class PriceModalComponent implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly catalogService = inject(CatalogService);

  @Input({ required: true }) variant!: Variant;
  @Input({ required: true }) warehouses: Warehouse[] = [];
  @Input() priceUnit: PriceUnit = 'pie_tablar';
  @Input() initialWarehouseId?: string;
  @Output() close = new EventEmitter<void>();
  @Output() saved = new EventEmitter<{ variantId: string; warehouseId: string; price: string }>();

  form!: FormGroup;
  submitting = false;
  errorMessage = '';

  get unitLabel(): string {
    return this.priceUnit === 'plancha' ? 'plancha' : 'pie tablar';
  }

  ngOnInit(): void {
    const selectedWh = this.initialWarehouseId ?? this.warehouses[0]?.id ?? '';
    const currentPrice = this.variant.prices?.find(p => p.warehouse_id === selectedWh)?.price ?? '';

    this.form = this.fb.group({
      warehouse_id: [selectedWh, Validators.required],
      price: [currentPrice, [Validators.required, Validators.min(0.0001)]]
    });
  }

  onWarehouseChange(): void {
    const whId = this.form.get('warehouse_id')?.value;
    const existing = this.variant.prices?.find(p => p.warehouse_id === whId)?.price ?? '';
    this.form.patchValue({ price: existing });
  }

  onSubmit(): void {
    if (this.form.invalid) return;
    this.submitting = true;
    this.errorMessage = '';

    const whId = this.form.value.warehouse_id;
    const price = String(this.form.value.price);

    this.catalogService.setVariantPrice(this.variant.id, whId, price).subscribe({
      next: () => {
        this.submitting = false;
        this.saved.emit({ variantId: this.variant.id, warehouseId: whId, price });
      },
      error: err => {
        this.submitting = false;
        this.errorMessage = err?.error?.error?.message ?? 'Error guardando precio';
      }
    });
  }
}
