package domain

import (
	"time"

	"github.com/google/uuid"
)

type BatchStatus string

const (
	BatchStatusValidando   BatchStatus = "validando"
	BatchStatusVistaPrevia BatchStatus = "vista_previa"
	BatchStatusConfirmado  BatchStatus = "confirmado"
	BatchStatusFallido     BatchStatus = "fallido"
	BatchStatusCancelado   BatchStatus = "cancelado"
)

type ImportBatch struct {
	ID                 uuid.UUID   `json:"id"`
	WarehouseID        uuid.UUID   `json:"warehouse_id"`
	Status             BatchStatus `json:"status"`
	FileName           string      `json:"file_name"`
	FileHash           string      `json:"file_hash"`
	BusinessDate       time.Time   `json:"business_date"`
	MovementDocumentID *uuid.UUID  `json:"movement_document_id,omitempty"`
	CreatedBy          uuid.UUID   `json:"created_by"`
	CreatedAt          time.Time   `json:"created_at"`
	ConfirmedAt        *time.Time  `json:"confirmed_at,omitempty"`
	ConfirmedBy        *uuid.UUID  `json:"confirmed_by,omitempty"`
}

type RowStatus string

const (
	RowStatusValida    RowStatus = "valida"
	RowStatusError     RowStatus = "error"
	RowStatusImportada RowStatus = "importada"
)

type ImportBatchRow struct {
	ID           int64          `json:"id"`
	BatchID      uuid.UUID      `json:"batch_id"`
	RowNumber    int            `json:"row_number"`
	RawData      map[string]any `json:"raw_data"`
	Status       RowStatus      `json:"status"`
	ErrorMessage *string        `json:"error_message,omitempty"`
	VariantID    *uuid.UUID     `json:"variant_id,omitempty"`
	Quantity     *int           `json:"quantity,omitempty"`
	UnitCost     *string        `json:"unit_cost,omitempty"`
}

type ImportSummary struct {
	TotalRows     int    `json:"total_rows"`
	ValidRows     int    `json:"valid_rows"`
	ErrorRows     int    `json:"error_rows"`
	TotalPieces   int    `json:"total_pieces"`
	TotalVolumePT string `json:"total_volume_pt"`
	TotalVolumeM2 string `json:"total_volume_m2"`
	TotalCost     string `json:"total_cost"`
}
