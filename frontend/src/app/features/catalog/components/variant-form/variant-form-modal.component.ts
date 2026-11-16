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
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
      <div class="w-full max-w-md rounded-2xl bg-white shadow-xl max-h-[90vh] flex flex-col overflow-hidden">
        <!-- Header -->
        <div class="flex items-center justify-between border-b border-gray-100 px-6 py-4">
          <h2 class="text-lg font-bold text-gray-900">
            {{ editingVariant ? 'Editar Atributos' : 'Nueva Variante' }}
          </h2>
          <button (click)="close.emit()" class="text-gray-400 hover:text-gray-600 text-2xl leading-none">
            &times;
          </button>
        </div>

        <!-- Formulario Dinámico -->
        <form [formGroup]="form" (ngSubmit)="onSubmit()" class="flex-1 overflow-y-auto p-6 space-y-4">
          @if (!editingVariant) {
            <!-- Selector de Familia / Producto -->
            <div>
              <label class="block text-xs font-semibold uppercase tracking-wider text-gray-600 mb-1">
                Producto Base *
              </label>
              <select formControlName="product_id" class="w-full rounded-xl border border-gray-300 px-4 py-2.5 text-sm focus:border-amber-600 focus:outline-none">
                <option value="">Selecciona un producto...</option>
                @for (prod of products; track prod.id) {
                  <option [value]="prod.id">{{ prod.name }} ({{ prod.code }})</option>
                }
              </select>
            </div>

            <!-- SKU opcional -->
            <div>
              <label class="block text-xs font-semibold uppercase tracking-wider text-gray-600 mb-1">
                SKU (Opcional, autogenerado si se omite)
              </label>
              <input type="text" formControlName="sku" placeholder="Ej. TAB-TOR-2X8X10"
                class="w-full rounded-xl border border-gray-300 px-4 py-2.5 text-sm uppercase focus:border-amber-600 focus:outline-none" />
            </div>
          }

          <!-- Campos Dinámicos de Atributos -->
          <div formGroupName="attributes" class="space-y-4 pt-2 border-t border-gray-100">
            <h3 class="text-xs font-bold uppercase tracking-wider text-amber-800">Especificaciones Técnicas</h3>

            @for (attr of attributeDefinitions; track attr.attribute_code) {
              <div>
                <label class="block text-xs font-semibold text-gray-700 mb-1">
                  {{ attr.name }}
                  @if (attr.is_required) { <span class="text-red-500">*</span> }
                  @if (attr.canonical_unit) {
                    <span class="text-gray-400 font-normal">({{ attr.canonical_unit }})</span>
                  }
                </label>

                @if (attr.data_type === 'enum') {
                  <select [formControlName]="attr.attribute_code"
                    class="w-full rounded-xl border border-gray-300 px-4 py-2.5 text-sm focus:border-amber-600 focus:outline-none capitalize">
                    <option value="">Seleccionar {{ attr.name }}...</option>
                    @for (opt of attr.options; track opt) {
                      <option [value]="opt">{{ opt }}</option>
                    }
                  </select>
                } @else if (attr.data_type === 'numero') {
                  <input type="number" step="any" [formControlName]="attr.attribute_code" [placeholder]="'Ej. 2' + (attr.canonical_unit ? ' ' + attr.canonical_unit : '')"
                    class="w-full rounded-xl border border-gray-300 px-4 py-2.5 text-sm focus:border-amber-600 focus:outline-none" />
                } @else {
                  <input type="text" [formControlName]="attr.attribute_code" [placeholder]="'Ingresar ' + attr.name.toLowerCase()"
                    class="w-full rounded-xl border border-gray-300 px-4 py-2.5 text-sm focus:border-amber-600 focus:outline-none" />
                }
              </div>
            }
          </div>

          @if (errorMessage) {
            <div class="rounded-xl bg-red-50 p-3 text-xs font-medium text-red-700 border border-red-200">
              {{ errorMessage }}
            </div>
          }

          <!-- Footer / Acciones -->
          <div class="pt-4 flex justify-end gap-3 border-t border-gray-100">
            <button type="button" (click)="close.emit()" [disabled]="submitting"
              class="px-5 py-2.5 rounded-xl border border-gray-300 text-sm font-semibold text-gray-700 hover:bg-gray-50">
              Cancelar
            </button>
            <button type="submit" [disabled]="form.invalid || submitting"
              class="px-5 py-2.5 rounded-xl bg-amber-700 text-sm font-semibold text-white hover:bg-amber-800 disabled:opacity-50">
              {{ submitting ? 'Guardando...' : (editingVariant ? 'Actualizar' : 'Crear Variante') }}
            </button>
          </div>
        </form>
      </div>
    </div>
  `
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
