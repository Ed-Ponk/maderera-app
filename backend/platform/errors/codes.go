package apperrors

type Code string

const (
	CodeInternalError          Code = "internal_error"
	CodeInvalidInput           Code = "invalid_input"
	CodeUnauthenticated        Code = "unauthenticated"
	CodePermissionDenied       Code = "permission_denied"
	CodeWarehouseOutOfScope    Code = "warehouse_out_of_scope"
	CodeUserInactive           Code = "user_inactive"
	CodeSessionRevoked         Code = "session_revoked"
	CodePasswordChangeRequired Code = "password_change_required"
	CodeTokenReused           Code = "token_reused"
	CodeInvalidOrigin         Code = "invalid_origin"
	CodeTooManyRequests        Code = "too_many_requests"
	CodeInsufficientStock      Code = "insufficient_stock"
	CodeNegativeStockForbidden Code = "negative_stock_forbidden"
	CodeCostAlreadyCompleted   Code = "cost_already_completed"
	CodeCostCompletionForbidden Code = "cost_completion_forbidden"
	CodeCostAdjustmentForbidden Code = "cost_adjustment_forbidden"
	CodeCostNotCompletable     Code = "cost_not_completable"
	CodeTransferAlreadyProcessed Code = "transfer_already_processed"
	CodeIdempotencyHashMismatch Code = "idempotency_hash_mismatch"
	CodeNotFound               Code = "not_found"
	CodeDatabaseError          Code = "database_error"
	CodeCannotDeactivateLastOwner Code = "cannot_deactivate_last_owner"
	CodeCannotChangeRoleLastOwner Code = "cannot_change_role_last_owner"
	CodeEmailAlreadyExists     Code = "email_already_exists"
	CodeWarehouseCodeAlreadyExists Code = "warehouse_code_already_exists"
)
