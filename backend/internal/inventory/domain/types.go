package domain

import (
	"time"

	"github.com/google/uuid"
)

type MovementType string

const (
	MovementTypeApertura      MovementType = "apertura"
	MovementTypeIngreso       MovementType = "ingreso"
	MovementTypeSalida        MovementType = "salida"
	MovementTypeAjuste        MovementType = "ajuste"
	MovementTypeReversion     MovementType = "reversion"
	MovementTypeTransferencia MovementType = "transferencia"
	MovementTypeCorte         MovementType = "corte"
)

func (t MovementType) IsValid() bool {
	switch t {
	case MovementTypeApertura,
		MovementTypeIngreso,
		MovementTypeSalida,
		MovementTypeAjuste,
		MovementTypeReversion,
		MovementTypeTransferencia,
		MovementTypeCorte:
		return true
	default:
		return false
	}
}

type MovementReason struct {
	ID                  uuid.UUID
	Code                string
	Name                string
	AppliesTo           MovementType
	RequiresObservation bool
	RequiresReference   bool
	IsActive            bool
	CreatedAt           time.Time
}

func (r MovementReason) Validate() error {
	if r.ID == uuid.Nil {
		return ErrEmptyReasonID
	}
	if r.Code == "" {
		return ErrEmptyReasonCode
	}
	if r.Name == "" {
		return ErrEmptyReasonName
	}
	if !r.AppliesTo.IsValid() {
		return ErrInvalidMovementType
	}
	return nil
}
