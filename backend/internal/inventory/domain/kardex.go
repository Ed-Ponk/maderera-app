package domain

import (
	"time"

	"github.com/google/uuid"
)

// KardexEntry representa un registro inmutable del historial de movimientos físicos de stock.
// Cumple con la restricción estricta de no exponer ni calcular costos en esta fase.
type KardexEntry struct {
	Seq            int64     `json:"seq"`
	DocumentID     uuid.UUID `json:"document_id"`
	DocumentType   string    `json:"document_type"`
	MovementType   string    `json:"movement_type"`
	ReasonCode     string    `json:"reason_code"`
	QuantityDelta  int       `json:"quantity_delta"`
	ResultingStock int       `json:"resulting_stock"`
	ReferenceText  string    `json:"reference_text,omitempty"`
	Observations   string    `json:"observations,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// KardexFilter encapsula los criterios de consulta para el historial de movimientos.
type KardexFilter struct {
	WarehouseID uuid.UUID
	VariantID   uuid.UUID
	StartDate   *time.Time
	EndDate     *time.Time
	Limit       int
	Offset      int
	AfterSeq    *int64
}
