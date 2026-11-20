export type TransferStatus = 'despachada' | 'recibida' | 'anulada';
export type DifferenceReason = 'faltante' | 'danado';

export interface TransferLine {
  id: string;
  transfer_id?: string;
  variant_id: string;
  quantity_dispatched: number;
  quantity_received?: number | null;
  difference_reason?: DifferenceReason | null;
  difference_observation?: string | null;
  unit_cost?: string | null;
  canonical_key?: string;
  variant_name?: string;
}

export interface Transfer {
  id: string;
  origin_warehouse_id: string;
  origin_warehouse_name?: string;
  destination_warehouse_id: string;
  destination_warehouse_name?: string;
  status: TransferStatus;
  dispatch_document_id: string;
  receive_document_id?: string | null;
  cancel_document_id?: string | null;
  created_by?: string;
  received_by?: string | null;
  cancelled_by?: string | null;
  dispatched_at: string;
  received_at?: string | null;
  cancelled_at?: string | null;
  lines: TransferLine[];
}

export interface DispatchTransferLinePayload {
  variant_id: string;
  quantity: number;
}

export interface DispatchTransferPayload {
  origin_warehouse_id: string;
  destination_warehouse_id: string;
  lines: DispatchTransferLinePayload[];
}

export interface ReceiveTransferLinePayload {
  transfer_line_id?: string;
  variant_id?: string;
  quantity_received: number;
  difference_reason?: DifferenceReason | null;
  difference_observation?: string;
}

export interface ReceiveTransferPayload {
  lines: ReceiveTransferLinePayload[];
}

export interface CancelTransferPayload {
  observations: string;
}
