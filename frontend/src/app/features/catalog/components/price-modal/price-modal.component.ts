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
    <div class="modal-overlay" (click)="onOverlayClick($event)">
      <div class="modal-card">
        <!-- Header -->
        <div class="modal-header">
          <div>
            <h2 class="modal-title">Fijar Precio de Venta</h2>
            <p class="modal-subtitle">{{ variant.sku }}</p>
          </div>
          <button class="modal-close" (click)="close.emit()" aria-label="Cerrar">
            &times;
          </button>
        </div>

        <!-- Form -->
        <form [formGroup]="form" (ngSubmit)="onSubmit()" class="modal-body">
          <!-- Sede -->
          <div class="form-group">
            <label class="form-label">
              Sede Operativa <span class="required">*</span>
            </label>
            <select formControlName="warehouse_id" (change)="onWarehouseChange()" class="form-select">
              @for (wh of warehouses; track wh.id) {
                <option [value]="wh.id">{{ wh.name }} ({{ wh.code }})</option>
              }
            </select>
          </div>

          <!-- Precio -->
          <div class="form-group">
            <label class="form-label">
              Precio en Soles (PEN) <span class="required">*</span>
            </label>
            <div class="input-with-prefix">
              <span class="input-prefix">S/</span>
              <input type="number" step="0.01" min="0.01" formControlName="price" placeholder="0.00"
                class="form-input price-input" />
              <span class="input-suffix">/ {{ unitLabel }}</span>
            </div>
            <span class="form-hint">Unidad canónica: {{ unitLabel }}.</span>
          </div>

          @if (errorMessage) {
            <div class="form-error-banner" role="alert">
              {{ errorMessage }}
            </div>
          }

          <!-- Footer -->
          <div class="modal-footer">
            <button type="button" class="btn-secondary" (click)="close.emit()" [disabled]="submitting">
              Cancelar
            </button>
            <button type="submit" class="btn-primary" [disabled]="form.invalid || submitting">
              {{ submitting ? 'Guardando...' : 'Guardar Precio' }}
            </button>
          </div>
        </form>
      </div>
    </div>
  `,
  styles: [`
    .modal-overlay {
      position: fixed;
      inset: 0;
      z-index: 100;
      display: flex;
      align-items: center;
      justify-content: center;
      background: rgba(0, 0, 0, 0.5);
      padding: var(--space-4);
      animation: fadeIn 0.15s ease;
    }
    .modal-card {
      width: 100%;
      max-width: 420px;
      background: var(--surface-card);
      border-radius: var(--radius-xl);
      box-shadow: var(--shadow-lg);
      overflow: hidden;
      display: flex;
      flex-direction: column;
    }
    .modal-header {
      display: flex;
      align-items: flex-start;
      justify-content: space-between;
      padding: var(--space-5) var(--space-6);
      border-bottom: 1px solid var(--border-light);
    }
    .modal-title {
      font-size: var(--font-lg);
      font-weight: 700;
      color: var(--text-primary);
      margin: 0;
    }
    .modal-subtitle {
      font-size: var(--font-sm);
      color: var(--text-tertiary);
      margin: 2px 0 0 0;
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
    }
    .modal-close {
      width: 32px;
      height: 32px;
      display: flex;
      align-items: center;
      justify-content: center;
      border-radius: var(--radius-md);
      background: none;
      border: none;
      font-size: 1.5rem;
      color: var(--text-muted);
      cursor: pointer;
      transition: all var(--transition-fast);
    }
    .modal-close:hover { background: var(--gray-100); color: var(--text-primary); }

    .modal-body {
      padding: var(--space-6);
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
    }
    .form-group {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
    }
    .form-label {
      font-size: var(--font-sm);
      font-weight: 600;
      color: var(--text-secondary);
    }
    .form-hint {
      font-size: var(--font-xs);
      color: var(--text-muted);
    }
    .required { color: var(--danger-500); }

    .form-input, .form-select {
      height: 44px;
      padding: 0 var(--space-3);
      border: 1px solid var(--border-medium);
      border-radius: var(--radius-lg);
      font-size: var(--font-base);
      color: var(--text-primary);
      background: var(--white);
      outline: none;
      transition: all var(--transition-fast);
      width: 100%;
    }
    .form-input:focus, .form-select:focus {
      border-color: var(--primary-500);
      box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.12);
    }

    .input-with-prefix {
      position: relative;
      display: flex;
      align-items: center;
    }
    .input-prefix {
      position: absolute;
      left: var(--space-3);
      color: var(--text-muted);
      font-weight: 600;
      font-size: var(--font-base);
      pointer-events: none;
    }
    .input-suffix {
      position: absolute;
      right: var(--space-3);
      color: var(--text-muted);
      font-size: var(--font-sm);
      pointer-events: none;
    }
    .price-input {
      padding-left: 2.25rem;
      padding-right: 5rem;
      font-weight: 600;
    }

    .form-error-banner {
      background: var(--danger-50);
      border: 1px solid var(--danger-100);
      color: var(--danger-700);
      padding: var(--space-3);
      border-radius: var(--radius-lg);
      font-size: var(--font-sm);
      font-weight: 500;
    }

    .modal-footer {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-3);
      padding-top: var(--space-4);
      border-top: 1px solid var(--border-light);
    }
    .btn-secondary, .btn-primary {
      height: 44px;
      padding: 0 var(--space-5);
      border-radius: var(--radius-lg);
      font-size: var(--font-base);
      font-weight: 600;
      cursor: pointer;
      border: none;
      transition: all var(--transition-fast);
    }
    .btn-secondary {
      background: var(--gray-100);
      color: var(--text-secondary);
      border: 1px solid var(--border-medium);
    }
    .btn-secondary:hover { background: var(--gray-200); }
    .btn-primary {
      background: var(--primary-500);
      color: var(--white);
    }
    .btn-primary:hover:not(:disabled) { background: #1d4ed8; }
    .btn-primary:disabled { opacity: 0.5; cursor: not-allowed; }
  `]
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

  onOverlayClick(event: MouseEvent): void {
    if ((event.target as HTMLElement).classList.contains('modal-overlay')) {
      this.close.emit();
    }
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
