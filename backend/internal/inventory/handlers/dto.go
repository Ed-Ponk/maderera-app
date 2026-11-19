package handlers

import (
	"time"

	"github.com/google/uuid"
)

// IngressLineItemRequest representa una línea dentro de la solicitud de ingreso.
// Prohibición estricta: NO contiene campos de costo unitario ni total.
type IngressLineItemRequest struct {
	VariantID uuid.UUID `json:"variant_id"`
	Quantity  int       `json:"quantity"`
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
