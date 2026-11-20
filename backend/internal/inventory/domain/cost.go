package domain

import (
	"errors"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrCostAlreadySet       = errors.New("la línea de movimiento ya cuenta con un costo registrado")
	ErrInvalidUnitCost      = errors.New("el costo unitario es inválido")
	ErrNegativeCost         = errors.New("el costo unitario no puede ser negativo")
	ErrTooManyDecimalsCost  = errors.New("el costo unitario no puede tener más de 4 decimales")
	ErrScientificCost       = errors.New("el costo unitario no admite notación científica")
	// ErrCostOnlyForIngress es temporal para las Fases 4 y 5. En la Fase 6 (Importación/Migración de saldos iniciales),
	// los movimientos de apertura histórica contarán con la vista y flujo dedicado "Apertura sin costo" para su valorización.
	ErrCostOnlyForIngress   = errors.New("solo se pueden costear líneas de documentos de ingreso")
	ErrCostReversedDocument = errors.New("no se puede costear una línea de un documento de ingreso revertido")
	ErrWarehouseForbidden   = errors.New("no tiene permisos para acceder a esta sede")
)

type MovementLineCost struct {
	ID           uuid.UUID
	LineID       uuid.UUID
	UnitCost     *big.Rat
	RegisteredBy uuid.UUID
	CreatedAt    time.Time
}

type PendingCostItem struct {
	Seq             int64
	LineID          uuid.UUID
	DocumentID      uuid.UUID
	WarehouseID     uuid.UUID
	VariantID       uuid.UUID
	ProductName     string
	CanonicalKey    string
	QuantityDelta   int
	ReferenceText   string
	Supplier        string
	CreatedAt       time.Time
	CreatedByUserID uuid.UUID
}

type MovementLineForCosting struct {
	LineID       uuid.UUID
	DocumentID   uuid.UUID
	WarehouseID  uuid.UUID
	DocumentType MovementType
	IsReversed   bool
	HasCost      bool
}

type UnregularizedStockItem struct {
	WarehouseID      uuid.UUID
	WarehouseName    string
	VariantID        uuid.UUID
	ProductName      string
	CanonicalKey     string
	CurrentStock     int
	LastExitDate     *time.Time
	LastObservations *string
}

var costRegex = regexp.MustCompile(`^\d{1,10}(\.\d{1,4})?$`)

// ValidateAndParseUnitCost valida estrictamente que el costo sea >= 0, con máximo 10 dígitos enteros,
// hasta 4 decimales y sin notación científica, fracciones ni caracteres especiales.
func ValidateAndParseUnitCost(raw string) (*big.Rat, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, ErrInvalidUnitCost
	}

	if strings.Contains(trimmed, "-") {
		return nil, ErrNegativeCost
	}
	if strings.ContainsAny(trimmed, "eE") {
		return nil, ErrScientificCost
	}
	if strings.Contains(trimmed, "+") {
		return nil, ErrInvalidUnitCost
	}

	if !costRegex.MatchString(trimmed) {
		// Diferenciar si falló específicamente por exceder 4 decimales
		parts := strings.Split(trimmed, ".")
		if len(parts) == 2 && len(parts[1]) > 4 {
			return nil, ErrTooManyDecimalsCost
		}
		return nil, ErrInvalidUnitCost
	}

	rat, ok := new(big.Rat).SetString(trimmed)
	if !ok {
		return nil, ErrInvalidUnitCost
	}
	if rat.Sign() < 0 {
		return nil, ErrNegativeCost
	}

	return rat, nil
}
