package domain

import "errors"

var (
	ErrInsufficientStock          = errors.New("insufficient stock for operation")
	ErrZeroQuantityDelta          = errors.New("quantity delta cannot be zero")
	ErrInvalidMovementType        = errors.New("invalid movement type")
	ErrEmptyWarehouseID           = errors.New("warehouse id cannot be empty")
	ErrEmptyVariantID             = errors.New("variant id cannot be empty")
	ErrEmptyUserID                = errors.New("user id cannot be empty")
	ErrObservationRequired        = errors.New("observation is mandatory for this movement")
	ErrReferenceRequired          = errors.New("reference text is mandatory for this operation")
	ErrMissingReversalTarget      = errors.New("reversal document must reference an original document")
	ErrCannotReverseTransferOrCut = errors.New("transfers and cuts cannot be reversed via standard movement reversal")
	ErrMismatchedReversionVariant = errors.New("reversion line variant must match original variant")
	ErrMismatchedReversionWarehouse = errors.New("reversion line warehouse must match original warehouse")
	ErrInvalidReversionDelta      = errors.New("reversion delta must be exactly opposite to original line")
	ErrWarehouseMismatch          = errors.New("line warehouse must match document warehouse for non-transfer operations")
	ErrZeroConsolidatedDelta      = errors.New("consolidated net delta for variant and warehouse cannot be zero")
	ErrReasonNotApplicable        = errors.New("movement reason does not apply to this document type")
)
