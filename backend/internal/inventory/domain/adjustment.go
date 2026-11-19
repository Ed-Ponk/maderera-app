package domain

import (
	"time"

	"github.com/google/uuid"
)

// AdjustmentLineSummary resume una línea de un documento de ajuste.
type AdjustmentLineSummary struct {
	ID            uuid.UUID `json:"id"`
	VariantID     uuid.UUID `json:"variant_id"`
	QuantityDelta int       `json:"quantity_delta"`
	Seq           int64     `json:"seq"`
}

// AdjustmentSummary modela la cabecera y detalle de un ajuste de inventario para listados administrativos.
type AdjustmentSummary struct {
	DocumentID   uuid.UUID               `json:"document_id"`
	WarehouseID  uuid.UUID               `json:"warehouse_id"`
	CreatedBy    uuid.UUID               `json:"created_by"`
	ReasonCode   string                  `json:"reason_code"`
	ReasonName   string                  `json:"reason_name"`
	Observations string                  `json:"observations"`
	CreatedAt    time.Time               `json:"created_at"`
	Lines        []AdjustmentLineSummary `json:"lines"`
}
