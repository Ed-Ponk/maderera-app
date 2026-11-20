package domain

import (
	"bytes"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

type MovementDocument struct {
	ID               uuid.UUID
	WarehouseID      uuid.UUID
	DocumentType     MovementType
	ReasonID         *uuid.UUID
	EntryDate        *time.Time
	Supplier         string
	ReferenceText    string
	Observations     string
	ReversalOfID     *uuid.UUID
	IsReversed       bool
	UserID           uuid.UUID
	CutID            *uuid.UUID
	WasteReasonID    *uuid.UUID
	WasteObservation string
	CreatedAt        time.Time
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

	// Validación de longitud máxima de campos textuales
	if len(d.Supplier) > 150 {
		return ErrSupplierTooLong
	}
	if len(d.ReferenceText) > 255 {
		return ErrReferenceTextTooLong
	}
	if len(d.Observations) > 2000 {
		return ErrObservationTooLong
	}

	// Validación de reversión en cabecera
	if d.DocumentType == MovementTypeReversion {
		if d.ReversalOfID == nil || *d.ReversalOfID == uuid.Nil {
			return ErrMissingReversalTarget
		}
	}

	// Validación del motivo contra el tipo de documento
	if reason != nil {
		if err := reason.Validate(); err != nil {
			return err
		}
		if !reason.IsActive {
			return ErrInactiveReason
		}
		if reason.AppliesTo != d.DocumentType {
			return ErrReasonNotApplicable
		}
		if reason.RequiresObservation && strings.TrimSpace(d.Observations) == "" {
			return ErrObservationRequired
		}
		if reason.RequiresReference && strings.TrimSpace(d.ReferenceText) == "" {
			return ErrReferenceRequired
		}
	}

	return nil
}

type MovementLine struct {
	ID                uuid.UUID
	DocumentID        uuid.UUID
	VariantID         uuid.UUID
	WarehouseID       uuid.UUID
	QuantityDelta     int
	IsUnstockedExit   bool
	ReversesLineID    *uuid.UUID
	ParentLineID      *uuid.UUID
	SourceEntryLineID *uuid.UUID
	Seq               int64
	CreatedAt         time.Time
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

		// Coherencia de ReversesLineID: obligatorio en reversiones, prohibido en los demás
		if doc.DocumentType == MovementTypeReversion {
			if l.ReversesLineID == nil || *l.ReversesLineID == uuid.Nil {
				return ErrReversionLineRequiresTarget
			}
		} else {
			if l.ReversesLineID != nil && *l.ReversesLineID != uuid.Nil {
				return ErrNonReversionLineCannotHaveTarget
			}
		}

		// Coherencia de signo según tipo de documento
		switch doc.DocumentType {
		case MovementTypeIngreso, MovementTypeApertura:
			if l.QuantityDelta <= 0 {
				return ErrPositiveDeltaRequired
			}
		case MovementTypeSalida:
			if l.QuantityDelta >= 0 {
				return ErrNegativeDeltaRequired
			}
		}

		// Regla de salida sin stock: solo en salidas y exige observación obligatoria
		if l.IsUnstockedExit {
			if doc.DocumentType != MovementTypeSalida {
				return ErrUnstockedExitMustBeSalida
			}
			if strings.TrimSpace(doc.Observations) == "" {
				return ErrUnstockedExitRequiresObservation
			}
		}
	}

	return nil
}

// MarkIfUnstocked evalúa la línea de salida contra el saldo disponible actual (currentStock).
// Retorna el saldo resultante. Si el saldo resultante es negativo y allowNegative es true,
// marca l.IsUnstockedExit = true. Si allowNegative es false y el saldo resultante es negativo,
// retorna ErrInsufficientStock sin mutar el saldo.
func (l *MovementLine) MarkIfUnstocked(currentStock int, allowNegative bool) (int, error) {
	if l.QuantityDelta >= 0 {
		return currentStock + l.QuantityDelta, nil
	}
	resultingStock := currentStock + l.QuantityDelta
	if resultingStock < 0 {
		if !allowNegative {
			return currentStock, ErrInsufficientStock
		}
		l.IsUnstockedExit = true
	}
	return resultingStock, nil
}

// MarkUnstockedLines evalúa en orden secuencial una lista de líneas de una misma variante contra su stock inicial.
// Marca IsUnstockedExit = true únicamente en las líneas que operen cuando el stock acumulado desciende o ya se encuentra en negativo.
func MarkUnstockedLines(lines []*MovementLine, initialStock int, allowNegative bool) (int, error) {
	runningStock := initialStock
	for _, l := range lines {
		var err error
		runningStock, err = l.MarkIfUnstocked(runningStock, allowNegative)
		if err != nil {
			return initialStock, err
		}
	}
	return runningStock, nil
}

func (l MovementLine) ValidateReversion(origLine *MovementLine) error {
	if origLine == nil {
		return ErrNilOriginalLine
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

	// Verificar que ninguna variante consolide a delta neto cero
	for _, totalDelta := range consolidated {
		if totalDelta == 0 {
			return nil, nil, ErrZeroConsolidatedDelta
		}
	}

	// Orden canónico lexicográfico: variant_id ASC, luego warehouse_id ASC
	keys := SortStockKeys(consolidated)
	return consolidated, keys, nil
}

// SortStockKeys ordena las claves de saldo en orden canónico determinista anti-deadlock (variant_id ASC, warehouse_id ASC)
func SortStockKeys(consolidated map[StockKey]int) []StockKey {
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
	return keys
}

// VerifyAndApplyConsolidatedStock valida exhaustivamente todos los deltas consolidados primero
// y aplica las mutaciones solo si todo es válido, previniendo mutaciones parciales en memoria.
func VerifyAndApplyConsolidatedStock(balances map[StockKey]*StockBalance, consolidated map[StockKey]int, allowNegative bool, now time.Time) error {
	type plannedUpdate struct {
		balance        *StockBalance
		resultingStock int
	}

	plan := make([]plannedUpdate, 0, len(consolidated))

	// Fase 1: Validación previa completa (cero mutación de saldos)
	for key, delta := range consolidated {
		bal, ok := balances[key]
		if !ok || bal == nil {
			return ErrMissingStockBalance
		}
		if delta == 0 {
			continue
		}
		resultingStock := bal.CurrentStock + delta
		if !allowNegative && resultingStock < 0 && resultingStock < bal.CurrentStock {
			return ErrInsufficientStock
		}
		plan = append(plan, plannedUpdate{
			balance:        bal,
			resultingStock: resultingStock,
		})
	}

	// Fase 2: Aplicación atómica de cambios
	for _, p := range plan {
		p.balance.CurrentStock = p.resultingStock
		p.balance.UpdatedAt = now
	}

	return nil
}
