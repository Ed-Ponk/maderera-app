package domain

import (
	"encoding/json"
	"math/big"
	"time"

	"github.com/google/uuid"
)

// MeasureProfile identifica el comportamiento geométrico y cubicación del producto.
type MeasureProfile string

const (
	MeasureProfileBoardFoot MeasureProfile = "pie_tablar"
	MeasureProfileBoard     MeasureProfile = "plancha"
	MeasureProfileUnit      MeasureProfile = "unidad"
)

// PriceUnit identifica la unidad de medida en la que se fijan los precios.
type PriceUnit string

const (
	PriceUnitBoardFoot PriceUnit = "pie_tablar"
	PriceUnitBoard     PriceUnit = "plancha"
)

// DataType define el tipo de dato de un atributo dinámico.
type DataType string

const (
	DataTypeText   DataType = "texto"
	DataTypeNumber DataType = "numero"
	DataTypeEnum   DataType = "enum"
)

// ProductType representa una categoría extensible del catálogo (ej. tablón, triplay).
type ProductType struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	MeasureProfile MeasureProfile `json:"measure_profile"`
	PriceUnit      PriceUnit      `json:"price_unit"`
	IsActive       bool           `json:"is_active"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

// AttributeDefinition define las reglas de un atributo dinámico para un tipo de producto.
type AttributeDefinition struct {
	ID            uuid.UUID       `json:"id"`
	ProductTypeID string          `json:"product_type_id"`
	AttributeCode string          `json:"attribute_code"`
	Name          string          `json:"name"`
	DataType      DataType        `json:"data_type"`
	IsRequired    bool            `json:"is_required"`
	Options       json.RawMessage `json:"options"`
	Unit          *string         `json:"unit,omitempty"`
	CanonicalUnit *string         `json:"canonical_unit,omitempty"`
	DisplayOrder  int             `json:"display_order"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// Product representa una familia comercial de productos.
type Product struct {
	ID            uuid.UUID `json:"id"`
	ProductTypeID string    `json:"product_type_id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	IsActive      bool      `json:"is_active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// NominalVolume contiene el volumen nominal derivado sin almacenar floats en base de datos.
type NominalVolume struct {
	BoardFeet   string `json:"board_feet"`
	CubicMeters string `json:"cubic_meters"`
}

// PriceView representa el precio vigente de una variante en una sede.
type PriceView struct {
	WarehouseID   uuid.UUID `json:"warehouse_id"`
	WarehouseCode string    `json:"warehouse_code"`
	Price         string    `json:"price"`
	PriceUnit     PriceUnit `json:"price_unit"`
}

// Variant representa la unidad transable con atributos físicos normalizados.
type Variant struct {
	ID            uuid.UUID       `json:"id"`
	ProductID     uuid.UUID       `json:"product_id"`
	ProductTypeID string          `json:"product_type_id"`
	Attributes    map[string]any  `json:"attributes"`
	CanonicalKey  string          `json:"canonical_key"`
	IsActive      bool            `json:"is_active"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
	NominalVolume *NominalVolume  `json:"nominal_volume,omitempty"`
	Prices        []PriceView     `json:"prices"`
}

// VariantPrice representa el registro histórico de precios en la base de datos.
type VariantPrice struct {
	ID          uuid.UUID  `json:"id"`
	VariantID   uuid.UUID  `json:"variant_id"`
	WarehouseID uuid.UUID  `json:"warehouse_id"`
	PricePEN    *big.Rat   `json:"price_pen"`
	ValidFrom   time.Time  `json:"valid_from"`
	ValidTo     *time.Time `json:"valid_to,omitempty"`
	CreatedBy   *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}
