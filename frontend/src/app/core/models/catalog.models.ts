export type MeasureProfile = 'pie_tablar' | 'plancha' | 'unidad';
export type PriceUnit = 'pie_tablar' | 'plancha';
export type AttributeDataType = 'texto' | 'numero' | 'enum';

export interface ProductType {
  id: string;
  name: string;
  description: string;
  measure_profile: MeasureProfile;
  price_unit: PriceUnit;
  is_active: boolean;
  created_at?: string;
  updated_at?: string;
}

export interface AttributeDefinition {
  id: string;
  product_type_id: string;
  attribute_code: string;
  name: string;
  data_type: AttributeDataType;
  is_required: boolean;
  options: string[];
  canonical_unit?: string;
  display_order: number;
}

export interface Product {
  id: string;
  product_type_id: string;
  code: string;
  name: string;
  description: string;
  is_active: boolean;
}

export interface NominalVolume {
  board_feet: string;
  cubic_meters: string;
}

export interface PriceView {
  warehouse_id: string;
  warehouse_code: string;
  price: string;
  price_unit: PriceUnit;
}

export interface Variant {
  id: string;
  product_id: string;
  product_type_id: string;
  sku: string;
  attributes: Record<string, any>;
  canonical_key: string;
  is_active: boolean;
  nominal_volume?: NominalVolume;
  prices: PriceView[];
  created_at?: string;
  updated_at?: string;
}
