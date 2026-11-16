package domain

import (
	"bytes"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MovementDocument struct {
	ID            uuid.UUID
	WarehouseID   uuid.UUID
	DocumentType  MovementType
	ReasonID      *uuid.UUID
	EntryDate     *time.Time
	Supplier      string
	ReferenceText string
	Observations  string
	ReversalOfID  *uuid.UUID
	UserID        uuid.UUID
	CreatedAt     time.Time
}

func (d MovementDocument) Validate(reason *MovementReason) error {
	if d.WarehouseID == uuid.Nil {
		return ErrEmptyWarehouseID
	}
	if !d.DocumentType.IsValid() {
		return ErrInvalidMovementType
	}
	if d.UserID == uuid.Nil {
		return ErrEmptyUserID
	}

	// Validación de reversión
	if d.DocumentType == MovementTypeReversion {
		if d.ReversalOfID == nil || *d.ReversalOfID == uuid.Nil {
			return ErrMissingReversalTarget
		}
	}

	// Validación del motivo contra el tipo de documento
	if reason != nil {
		if reason.AppliesTo != d.DocumentType {
			return ErrReasonNotApplicable
		}
		if reason.RequiresObservation && strings.TrimSpace(d.Observations) == "" {
			return ErrObservationRequired
		}
		if d.DocumentType == MovementTypeSalida && reason.Code == "venta_mostrador" {
			if strings.TrimSpace(d.ReferenceText) == "" {
				return ErrReferenceRequired
			}
		}
	}

	return nil
}

type MovementLine struct {
	ID              uuid.UUID
	DocumentID      uuid.UUID
	VariantID       uuid.UUID
	WarehouseID     uuid.UUID
	QuantityDelta   int
	IsUnstockedExit bool
	ReversesLineID  *uuid.UUID
	Seq             int64
	CreatedAt       time.Time
}

func (l MovementLine) Validate(doc *MovementDocument) error {
	if l.VariantID == uuid.Nil {
		return ErrEmptyVariantID
	}
	if l.WarehouseID == uuid.Nil {
		return ErrEmptyWarehouseID
	}
	if l.QuantityDelta == 0 {
		return ErrZeroQuantityDelta
	}

	if doc != nil {
		// Coherencia de sede en documentos locales (no aplica a transferencias)
		if doc.DocumentType != MovementTypeTransferencia && l.WarehouseID != doc.WarehouseID {
			return ErrWarehouseMismatch
		}

		// Coherencia de signo según tipo de documento
		switch doc.DocumentType {
		case MovementTypeIngreso, MovementTypeApertura:
			if l.QuantityDelta <= 0 {
				return errorsNew("ingreso y apertura exigen quantity_delta positivo")
			}
		case MovementTypeSalida:
			if l.QuantityDelta >= 0 {
				return errorsNew("salida exige quantity_delta negativo")
			}
		}
	}

	return nil
}

func (l MovementLine) ValidateReversion(origLine *MovementLine) error {
	if origLine == nil {
		return errorsNew("original line to reverse cannot be nil")
	}
	if l.VariantID != origLine.VariantID {
		return ErrMismatchedReversionVariant
	}
	if l.WarehouseID != origLine.WarehouseID {
		return ErrMismatchedReversionWarehouse
	}
	if l.QuantityDelta != -origLine.QuantityDelta {
		return ErrInvalidReversionDelta
	}
	return nil
}

// StockKey identifica la partición física única de saldo (variante, sede)
type StockKey struct {
	VariantID   uuid.UUID
	WarehouseID uuid.UUID
}

// ConsolidateLines agrupa en memoria las líneas del mismo (variant_id, warehouse_id)
// sumando sus deltas algebraicos y retorna las claves en orden canónico anti-deadlock (variant_id ASC, warehouse_id ASC).
// Si la suma neta de deltas para cualquier variante resulta en cero, retorna ErrZeroConsolidatedDelta.
func ConsolidateLines(lines []MovementLine) (map[StockKey]int, []StockKey, error) {
	consolidated := make(map[StockKey]int)

	for _, l := range lines {
		if l.VariantID == uuid.Nil {
			return nil, nil, ErrEmptyVariantID
		}
		if l.WarehouseID == uuid.Nil {
			return nil, nil, ErrEmptyWarehouseID
		}
		if l.QuantityDelta == 0 {
			return nil, nil, ErrZeroQuantityDelta
		}

		key := StockKey{VariantID: l.VariantID, WarehouseID: l.WarehouseID}
		consolidated[key] += l.QuantityDelta
	}

	// Verificar que ninguna variante consolide a delta cero
	for _, totalDelta := range consolidated {
		if totalDelta == 0 {
			return nil, nil, ErrZeroConsolidatedDelta
		}
	}

	// Orden canónico lexicográfico: variant_id ASC, luego warehouse_id ASC
	keys := make([]StockKey, 0, len(consolidated))
	for k := range consolidated {
		keys = append(keys, k)
	}

	sort.Slice(keys, func(i, j int) bool {
		cmpV := bytes.Compare(keys[i].VariantID[:], keys[j].VariantID[:])
		if cmpV != 0 {
			return cmpV < 0
		}
		return bytes.Compare(keys[i].WarehouseID[:], keys[j].WarehouseID[:]) < 0
	})

	return consolidated, keys, nil
}

// VerifyAndApplyConsolidatedStock valida y aplica la suma neta consolidada sobre el balance correspondiente.
// La verificación de suficiencia de saldo opera sobre el total consolidado, no línea por línea.
func VerifyAndApplyConsolidatedStock(balances map[StockKey]*StockBalance, consolidated map[StockKey]int, allowNegative bool, now time.Time) error {
	for key, delta := range consolidated {
		bal, ok := balances[key]
		if !ok || bal == nil {
			return errorsNew("missing stock balance for variant and warehouse")
		}
		if _, err := bal.ApplyDelta(delta, allowNegative, now); err != nil {
			return err
		}
	}
	return nil
}
