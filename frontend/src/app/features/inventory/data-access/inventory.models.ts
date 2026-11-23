export interface StockBalanceItem {
  variant_id: string;
  warehouse_id: string;
  current_stock: number;
  updated_at: string;
  product_name?: string;
  canonical_key?: string;
  sku?: string;
}

export interface ConsolidatedVariantStock {
  variant_id: string;
  total_stock: number;
  product_name?: string;
  canonical_key?: string;
  warehouse_balances: StockBalanceItem[];
}

export interface KardexEntry {
  seq: number;
  document_id: string;
  document_type: string;
  movement_type: string;
  reason_code: string;
  quantity_delta: number;
  resulting_stock: number;
  reference_text?: string;
  observations?: string;
  created_at: string;
}

export interface IngressLineItem {
  variant_id: string;
  quantity: number;
  unit_cost?: string;
  variant_name?: string;
  canonical_key?: string;
}

export interface RegisterIngressRequest {
  warehouse_id: string;
  reason_code: string;
  supplier?: string;
  reference_text?: string;
  observations?: string;
  lines: Array<{
    variant_id: string;
    quantity: number;
    unit_cost?: string;
  }>;
}

export interface ExitLineItem {
  variant_id: string;
  quantity: number;
  variant_name?: string;
  canonical_key?: string;
  current_stock?: number;
}

export interface RegisterExitRequest {
  warehouse_id: string;
  reason_code: string;
  reference_text?: string;
  observations?: string;
  lines: Array<{
    variant_id: string;
    quantity: number;
  }>;
}

export interface AdjustmentLineItem {
  variant_id: string;
  quantity_delta: number;
  variant_name?: string;
  canonical_key?: string;
  current_stock?: number;
}

export interface RegisterAdjustmentRequest {
  warehouse_id: string;
  reason_code: string;
  reference_text?: string;
  observations: string;
  lines: Array<{
    variant_id: string;
    quantity_delta: number;
  }>;
}

export interface RegisterReversalRequest {
  document_id: string;
  reason_code: string;
  observations: string;
}

export interface MovementResponse {
  document_id: string;
  warehouse_id: string;
  status: string;
  created_at: string;
  is_replay?: boolean;
}

export interface PendingCostItem {
  seq: number;
  line_id: string;
  document_id: string;
  warehouse_id: string;
  variant_id: string;
  product_name: string;
  canonical_key: string;
  quantity: number;
  reference_text?: string;
  supplier?: string;
  created_at: string;
  created_by_user_id: string;
}

export interface ListPendingCostsResponse {
  items: PendingCostItem[];
  next_cursor?: number;
}

export interface CompleteCostResponse {
  line_id: string;
  unit_cost: string;
  created_at: string;
}

export interface UnregularizedStockItem {
  warehouse_id: string;
  warehouse_name: string;
  variant_id: string;
  product_name: string;
  canonical_key: string;
  current_stock: number;
  last_exit_date?: string;
  last_observations?: string;
}

export interface ListUnregularizedResponse {
  items: UnregularizedStockItem[];
}

export interface ApiErrorEnvelope {
  error: {
    code: string;
    message: string;
    request_id?: string;
    details?: Record<string, unknown>;
  };
}

export interface CutPieceRequest {
  variant_id: string;
  quantity: number;
}

export interface RegisterCutRequest {
  warehouse_id: string;
  original_variant_id: string;
  pieces: CutPieceRequest[];
  waste_reason_code?: string;
  waste_observation?: string;
  observations?: string;
}

export interface CutResponse {
  document_id: string;
  cut_id: string;
  warehouse_id: string;
  has_waste: boolean;
  waste_amount?: string;
  total_pieces: number;
  created_at: string;
  is_replay?: boolean;
}

export type BatchStatus = 'validando' | 'vista_previa' | 'confirmado' | 'fallido' | 'cancelado';

export interface RowErrorDTO {
  row_number: number;
  raw_data: Record<string, any>;
  error_code: string;
  error_message: string;
}

export interface ImportSummary {
  total_rows: number;
  valid_rows: number;
  error_rows: number;
  total_pieces: number;
  total_volume_pt: string;
  total_volume_m2: string;
  total_cost: string;
}

export interface ValidateImportResult {
  batch_id: string;
  status: BatchStatus;
  file_name: string;
  total_rows: number;
  valid_rows: number;
  error_rows: number;
  errors?: RowErrorDTO[];
  summary?: ImportSummary;
}

export interface ConfirmImportResult {
  batch_id: string;
  document_id: string;
  total_lines: number;
  created_at: string;
}


