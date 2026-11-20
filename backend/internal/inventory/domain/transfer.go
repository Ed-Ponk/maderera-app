package domain

import (
	"time"

	"github.com/google/uuid"
)

type TransferStatus string

const (
	TransferStatusDespachada TransferStatus = "despachada"
	TransferStatusRecibida   TransferStatus = "recibida"
	TransferStatusAnulada    TransferStatus = "anulada"
)

func (s TransferStatus) IsValid() bool {
	switch s {
	case TransferStatusDespachada, TransferStatusRecibida, TransferStatusAnulada:
		return true
	default:
		return false
	}
}

type DifferenceReason string

const (
	DifferenceReasonFaltante DifferenceReason = "faltante"
	DifferenceReasonDanado   DifferenceReason = "danado"
)

func (r DifferenceReason) IsValid() bool {
	switch r {
	case DifferenceReasonFaltante, DifferenceReasonDanado:
		return true
	default:
		return false
	}
}

type TransferLine struct {
	ID                    uuid.UUID
	TransferID            uuid.UUID
	VariantID             uuid.UUID
	QuantityDispatched    int
	QuantityReceived      *int
	DifferenceReason      *DifferenceReason
	DifferenceObservation string
	SourceMovementLineID  *uuid.UUID
	UnitCost              *string // Resolved by reference from source movement line
	CreatedAt             time.Time
}

type Transfer struct {
	ID                     uuid.UUID
	OriginWarehouseID      uuid.UUID
	DestinationWarehouseID uuid.UUID
	Status                 TransferStatus
	DispatchDocumentID     uuid.UUID
	ReceiveDocumentID      *uuid.UUID
	CancelDocumentID       *uuid.UUID
	CreatedBy              uuid.UUID
	ReceivedBy             *uuid.UUID
	CancelledBy            *uuid.UUID
	DispatchedAt           time.Time
	ReceivedAt             *time.Time
	CancelledAt            *time.Time
	Lines                  []TransferLine
}

func (t Transfer) ValidateDispatch() error {
	if t.OriginWarehouseID == uuid.Nil || t.DestinationWarehouseID == uuid.Nil {
		return ErrEmptyWarehouseID
	}
	if t.OriginWarehouseID == t.DestinationWarehouseID {
		return ErrSameWarehouseTransfer
	}
	if t.CreatedBy == uuid.Nil {
		return ErrEmptyUserID
	}
	if len(t.Lines) == 0 {
		return ErrZeroQuantityDelta
	}

	for _, l := range t.Lines {
		if l.VariantID == uuid.Nil {
			return ErrEmptyVariantID
		}
		if l.QuantityDispatched <= 0 {
			return ErrPositiveDeltaRequired
		}
	}
	return nil
}

type ReceiveLineItem struct {
	VariantID             uuid.UUID
	QuantityReceived      int
	DifferenceReason      *DifferenceReason
	DifferenceObservation string
}

func (t Transfer) ValidateReceive(items []ReceiveLineItem) error {
	if t.Status == TransferStatusRecibida {
		return ErrInvalidTransition
	}
	if t.Status != TransferStatusDespachada {
		return ErrInvalidTransition
	}

	lineMap := make(map[uuid.UUID]TransferLine, len(t.Lines))
	for _, l := range t.Lines {
		lineMap[l.VariantID] = l
	}

	for _, item := range items {
		line, exists := lineMap[item.VariantID]
		if !exists {
			return ErrEmptyVariantID
		}

		if item.QuantityReceived < 0 || item.QuantityReceived > line.QuantityDispatched {
			return ErrInvalidQuantityReceived
		}

		if item.QuantityReceived < line.QuantityDispatched {
			if item.DifferenceReason == nil {
				return ErrDifferenceReasonRequired
			}
			if !item.DifferenceReason.IsValid() {
				return ErrInvalidDifferenceReason
			}
		} else {
			if item.DifferenceReason != nil {
				return ErrUnexpectedDifferenceReason
			}
		}
	}

	return nil
}

func (t Transfer) ValidateCancel() error {
	if t.Status == TransferStatusRecibida {
		return ErrCannotCancelReceivedTransfer
	}
	if t.Status != TransferStatusDespachada {
		return ErrInvalidTransition
	}
	return nil
}
