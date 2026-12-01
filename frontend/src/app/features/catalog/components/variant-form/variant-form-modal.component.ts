import { Component, EventEmitter, Input, Output, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormBuilder, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { AttributeDefinition, Product, Variant } from '../../../../core/models/catalog.models';
import { CatalogService } from '../../../../core/services/catalog.service';

@Component({
  selector: 'app-variant-form-modal',
  standalone: true,
  imports: [CommonModule, ReactiveFormsModule],
  template: `
    <div class="modal-overlay" (click)="onOverlayClick($event)">
      <div class="modal-card">
        <!-- Header -->
        <div class="modal-header">
          <h2 class="modal-title">
            {{ editingVariant ? 'Editar Atributos' : 'Nueva Variante' }}
          </h2>
          <button class="modal-close" (click)="close.emit()" aria-label="Cerrar">
            &times;
          </button>
        </div>

        <!-- Form -->
        <form [formGroup]="form" (ngSubmit)="onSubmit()" class="modal-body">
          @if (!editingVariant) {
            <!-- Product Selector -->
            <div class="form-group">
              <label class="form-label">
                Producto Base <span class="required">*</span>
              </label>
              <select formControlName="product_id" class="form-select">
                <option value="">Selecciona un producto...</option>
                @for (prod of products; track prod.id) {
                  <option [value]="prod.id">{{ prod.name }} ({{ prod.code }})</option>
                }
              </select>
            </div>

            <!-- SKU -->
            <div class="form-group">
              <label class="form-label">SKU</label>
              <span class="form-hint">Opcional — se autogenera si se omite</span>
              <input type="text" formControlName="sku" placeholder="Ej. TAB-TOR-2X8X10"
                class="form-input" style="text-transform: uppercase;" />
            </div>
          }

          <!-- Dynamic Attributes -->
          <fieldset formGroupName="attributes" class="form-fieldset">
            <legend class="fieldset-legend">Especificaciones Técnicas</legend>

            @for (attr of attributeDefinitions; track attr.attribute_code) {
              <div class="form-group">
                <label class="form-label">
                  {{ attr.name }}
                  @if (attr.is_required) { <span class="required">*</span> }
                  @if (attr.canonical_unit) {
                    <span class="form-unit">({{ attr.canonical_unit }})</span>
                  }
                </label>

                @if (attr.data_type === 'enum') {
                  <select [formControlName]="attr.attribute_code" class="form-select" style="text-transform: capitalize;">
                    <option value="">Seleccionar {{ attr.name }}...</option>
                    @for (opt of attr.options; track opt) {
                      <option [value]="opt">{{ opt }}</option>
                    }
                  </select>
                } @else if (attr.data_type === 'numero') {
                  <input type="number" step="any" [formControlName]="attr.attribute_code"
                    [placeholder]="'Ej. 2' + (attr.canonical_unit ? ' ' + attr.canonical_unit : '')"
                    class="form-input" />
                } @else {
                  <input type="text" [formControlName]="attr.attribute_code"
                    [placeholder]="'Ingresar ' + attr.name.toLowerCase()"
                    class="form-input" />
                }
              </div>
            }
          </fieldset>

          @if (errorMessage) {
            <div class="form-error-banner" role="alert">
              {{ errorMessage }}
            </div>
          }

          <!-- Footer Actions -->
          <div class="modal-footer">
            <button type="button" class="btn-secondary" (click)="close.emit()" [disabled]="submitting">
              Cancelar
            </button>
            <button type="submit" class="btn-primary" [disabled]="form.invalid || submitting">
              {{ submitting ? 'Guardando...' : (editingVariant ? 'Actualizar' : 'Crear Variante') }}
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
      max-width: 480px;
      background: var(--surface-card);
      border-radius: var(--radius-xl);
      box-shadow: var(--shadow-lg);
      max-height: 90vh;
      display: flex;
      flex-direction: column;
      overflow: hidden;
    }
    .modal-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: var(--space-5) var(--space-6);
      border-bottom: 1px solid var(--border-light);
      flex-shrink: 0;
    }
    .modal-title {
      font-size: var(--font-lg);
      font-weight: 700;
      color: var(--text-primary);
      margin: 0;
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
      flex: 1;
      overflow-y: auto;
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
    .form-unit {
      font-weight: 400;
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
    .form-input::placeholder { color: var(--text-muted); }

    .form-fieldset {
      border: none;
      padding: var(--space-4) 0 0 0;
      margin: 0;
      border-top: 1px solid var(--border-light);
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
    }
    .fieldset-legend {
      font-size: var(--font-xs);
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--primary-600);
      padding: 0;
      margin-bottom: var(--space-2);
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
export class VariantFormModalComponent implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly catalogService = inject(CatalogService);

  @Input() products: Product[] = [];
  @Input() attributeDefinitions: AttributeDefinition[] = [];
  @Input() editingVariant: Variant | null = null;
  @Output() close = new EventEmitter<void>();
  @Output() saved = new EventEmitter<Variant>();

  form!: FormGroup;
  submitting = false;
  errorMessage = '';

  ngOnInit(): void {
    const attrGroup: Record<string, any> = {};

    for (const def of this.attributeDefinitions) {
      const validators = def.is_required ? [Validators.required] : [];
      const initialVal = this.editingVariant?.attributes?.[def.attribute_code] ?? '';
      attrGroup[def.attribute_code] = [initialVal, validators];
    }

    if (this.editingVariant) {
      this.form = this.fb.group({
        attributes: this.fb.group(attrGroup)
      });
    } else {
      this.form = this.fb.group({
        product_id: [this.products[0]?.id ?? '', Validators.required],
        sku: [''],
        attributes: this.fb.group(attrGroup)
      });
    }
  }

  onOverlayClick(event: MouseEvent): void {
    if ((event.target as HTMLElement).classList.contains('modal-overlay')) {
      this.close.emit();
    }
  }

  onSubmit(): void {
    if (this.form.invalid) return;
    this.submitting = true;
    this.errorMessage = '';

    const raw = this.form.value;

    if (this.editingVariant) {
      this.catalogService.updateVariant(this.editingVariant.id, { attributes: raw.attributes }).subscribe({
        next: updated => {
          this.submitting = false;
          this.saved.emit(updated);
        },
        error: err => {
          this.submitting = false;
          this.errorMessage = err?.error?.error?.message ?? 'Error actualizando atributos de variante';
        }
      });
    } else {
      this.catalogService.createVariant({
        product_id: raw.product_id,
        sku: raw.sku ? raw.sku.trim().toUpperCase() : undefined,
        attributes: raw.attributes
      }).subscribe({
        next: created => {
          this.submitting = false;
          this.saved.emit(created);
        },
        error: err => {
          this.submitting = false;
          this.errorMessage = err?.error?.error?.message ?? 'Error creando variante';
        }
      });
    }
  }
}
