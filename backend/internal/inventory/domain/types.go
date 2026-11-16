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
	IsActive            bool
	CreatedAt           time.Time
}

func (r MovementReason) Validate() error {
	if r.ID == uuid.Nil {
		return errorsNew("reason id cannot be empty")
	}
	if r.Code == "" {
		return errorsNew("reason code cannot be empty")
	}
	if r.Name == "" {
		return errorsNew("reason name cannot be empty")
	}
	if !r.AppliesTo.IsValid() {
		return ErrInvalidMovementType
	}
	return nil
}

func errorsNew(msg string) error {
	return &domainError{msg: msg}
}

type domainError struct {
	msg string
}

func (e *domainError) Error() string {
	return e.msg
}
