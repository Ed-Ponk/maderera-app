package handlers

import (
	"time"

	"github.com/google/uuid"
)

// IngressLineItemRequest representa una línea dentro de la solicitud de ingreso.
// unit_cost es opcional para Dueño/Admin y prohibido para Encargado.
type IngressLineItemRequest struct {
	VariantID uuid.UUID `json:"variant_id"`
	Quantity  int       `json:"quantity"`
	UnitCost  *string   `json:"unit_cost,omitempty"`
}

// RegisterIngressRequest encapsula el payload para registrar un nuevo ingreso de mercadería.
type RegisterIngressRequest struct {
	WarehouseID   uuid.UUID                `json:"warehouse_id"`
	ReasonCode    string                   `json:"reason_code"`
	Supplier      string                   `json:"supplier,omitempty"`
	ReferenceText string                   `json:"reference_text,omitempty"`
	Observations  string                   `json:"observations,omitempty"`
	Lines         []IngressLineItemRequest `json:"lines"`
}

// ExitLineItemRequest representa una línea dentro de la solicitud de salida de inventario.
// Prohibición estricta: NO contiene campos de costo.
type ExitLineItemRequest struct {
	VariantID uuid.UUID `json:"variant_id"`
	Quantity  int       `json:"quantity"`
}

// RegisterExitRequest encapsula el payload para registrar una salida de inventario.
type RegisterExitRequest struct {
	WarehouseID   uuid.UUID             `json:"warehouse_id"`
	ReasonCode    string                `json:"reason_code"`
	ReferenceText string                `json:"reference_text,omitempty"`
	Observations  string                `json:"observations,omitempty"`
	Lines         []ExitLineItemRequest `json:"lines"`
}

// MovementResponse representa la respuesta exitosa inmutable para cualquier operación de movimiento.
type MovementResponse struct {
	DocumentID  uuid.UUID `json:"document_id"`
	WarehouseID uuid.UUID `json:"warehouse_id"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	IsReplay    bool      `json:"is_replay,omitempty"`
}

// AdjustmentLineItemRequest representa una línea dentro de la solicitud de ajuste.
// Cero campos de costo.
type AdjustmentLineItemRequest struct {
	VariantID     uuid.UUID `json:"variant_id"`
	QuantityDelta int       `json:"quantity_delta"`
}

// RegisterAdjustmentRequest encapsula el payload para registrar un ajuste de inventario.
type RegisterAdjustmentRequest struct {
	WarehouseID   uuid.UUID                   `json:"warehouse_id"`
	ReasonCode    string                      `json:"reason_code"`
	ReferenceText string                      `json:"reference_text,omitempty"`
	Observations  string                      `json:"observations"`
	Lines         []AdjustmentLineItemRequest `json:"lines"`
}

// RegisterReversalRequest encapsula el payload para registrar la reversión de un documento completo.
type RegisterReversalRequest struct {
	DocumentID   uuid.UUID `json:"document_id"`
	ReasonCode   string    `json:"reason_code"`
	Observations string    `json:"observations"`
}

// ReconciliationResponse encapsula el reporte de conciliación de saldos y alertas emitidas.
type ReconciliationResponse struct {
	TotalDiscrepancies int         `json:"total_discrepancies"`
	AlertsEmitted      int         `json:"alerts_emitted"`
	Discrepancies      interface{} `json:"discrepancies"`
}

// CompleteCostRequest encapsula el payload para registrar el costo unitario de una línea.
type CompleteCostRequest struct {
	UnitCost string `json:"unit_cost"`
}

// CompleteCostResponse representa la respuesta exitosa tras costear una línea.
type CompleteCostResponse struct {
	LineID    uuid.UUID `json:"line_id"`
	UnitCost  string    `json:"unit_cost"`
	CreatedAt time.Time `json:"created_at"`
}

// PendingCostItemResponse representa una línea pendiente de valorización.
type PendingCostItemResponse struct {
	Seq             int64     `json:"seq"`
	LineID          uuid.UUID `json:"line_id"`
	DocumentID      uuid.UUID `json:"document_id"`
	WarehouseID     uuid.UUID `json:"warehouse_id"`
	VariantID       uuid.UUID `json:"variant_id"`
	ProductName     string    `json:"product_name"`
	CanonicalKey    string    `json:"canonical_key"`
	Quantity        int       `json:"quantity"`
	ReferenceText   string    `json:"reference_text,omitempty"`
	Supplier        string    `json:"supplier,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	CreatedByUserID uuid.UUID `json:"created_by_user_id"`
}

// ListPendingCostsResponse encapsula la lista paginada de costos pendientes.
type ListPendingCostsResponse struct {
	Items      []PendingCostItemResponse `json:"items"`
	NextCursor *int64                    `json:"next_cursor,omitempty"`
}

// UnregularizedItemResponse representa un saldo negativo que requiere regularización.
type UnregularizedItemResponse struct {
	WarehouseID      uuid.UUID  `json:"warehouse_id"`
	WarehouseName    string     `json:"warehouse_name"`
	VariantID        uuid.UUID  `json:"variant_id"`
	ProductName      string     `json:"product_name"`
	CanonicalKey     string     `json:"canonical_key"`
	CurrentStock     int        `json:"current_stock"`
	LastExitDate     *time.Time `json:"last_exit_date,omitempty"`
	LastObservations *string    `json:"last_observations,omitempty"`
}

// ListUnregularizedResponse encapsula la lista de saldos negativos.
type ListUnregularizedResponse struct {
	Items []UnregularizedItemResponse `json:"items"`
}

// DispatchTransferLineRequest representa una línea dentro de la solicitud de despacho de transferencia.
type DispatchTransferLineRequest struct {
	VariantID uuid.UUID `json:"variant_id"`
	Quantity  int       `json:"quantity"`
}

// DispatchTransferRequest encapsula el payload para despachar una transferencia entre sedes.
type DispatchTransferRequest struct {
	OriginWarehouseID      uuid.UUID                     `json:"origin_warehouse_id"`
	DestinationWarehouseID uuid.UUID                     `json:"destination_warehouse_id"`
	Lines                  []DispatchTransferLineRequest `json:"lines"`
}

// ReceiveTransferLineRequest representa una línea dentro de la recepción de transferencia.
type ReceiveTransferLineRequest struct {
	TransferLineID        *uuid.UUID `json:"transfer_line_id,omitempty"`
	VariantID             *uuid.UUID `json:"variant_id,omitempty"`
	QuantityReceived      int        `json:"quantity_received"`
	DifferenceReason      *string    `json:"difference_reason,omitempty"`
	DifferenceObservation string     `json:"difference_observation,omitempty"`
}

// ReceiveTransferRequest encapsula el payload para recibir una transferencia en sede destino.
type ReceiveTransferRequest struct {
	Lines []ReceiveTransferLineRequest `json:"lines"`
}

// CancelTransferRequest encapsula el payload para anular una transferencia despachada.
type CancelTransferRequest struct {
	Observations string `json:"observations,omitempty"`
}

// CutPieceRequest representa una pieza resultante del corte.
type CutPieceRequest struct {
	VariantID uuid.UUID `json:"variant_id"`
	Quantity  int       `json:"quantity"`
}

// RegisterCutRequest encapsula el payload para registrar un corte atómico de pieza.
type RegisterCutRequest struct {
	WarehouseID       uuid.UUID         `json:"warehouse_id"`
	OriginalVariantID *uuid.UUID        `json:"original_variant_id,omitempty"`
	SourceVariantID   *uuid.UUID        `json:"source_variant_id,omitempty"`
	SourceQuantity    int               `json:"source_quantity,omitempty"`
	WasteReasonID     *uuid.UUID        `json:"waste_reason_id,omitempty"`
	WasteReasonCode   *string           `json:"waste_reason_code,omitempty"`
	WasteObservation  string            `json:"waste_observation,omitempty"`
	Observations      string            `json:"observations,omitempty"`
	Pieces            []CutPieceRequest `json:"pieces,omitempty"`
	Cuts              []CutPieceRequest `json:"cuts,omitempty"`
}

// CutResponse representa la respuesta exitosa tras registrar un corte.
type CutResponse struct {
	DocumentID  uuid.UUID `json:"document_id"`
	CutID       uuid.UUID `json:"cut_id"`
	WarehouseID uuid.UUID `json:"warehouse_id"`
	HasWaste    bool      `json:"has_waste"`
	WasteAmount string    `json:"waste_amount,omitempty"`
	TotalPieces int       `json:"total_pieces"`
	CreatedAt   time.Time `json:"created_at"`
	IsReplay    bool      `json:"is_replay,omitempty"`
}

