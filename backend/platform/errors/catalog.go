package apperrors

import "net/http"

type ErrorDefinition struct {
	HTTPStatus int
	Message    string
}

var catalog = map[Code]ErrorDefinition{
	CodeInternalError: {
		HTTPStatus: http.StatusInternalServerError,
		Message:    "Ocurrió un error interno en el servidor. Por favor, reintente.",
	},
	CodeInvalidInput: {
		HTTPStatus: http.StatusBadRequest,
		Message:    "Los datos proporcionados son inválidos o están incompletos.",
	},
	CodeUnauthenticated: {
		HTTPStatus: http.StatusUnauthorized,
		Message:    "Credenciales incorrectas o sesión no iniciada.",
	},
	CodePermissionDenied: {
		HTTPStatus: http.StatusForbidden,
		Message:    "No tienes autorización para realizar esta acción.",
	},
	CodeWarehouseOutOfScope: {
		HTTPStatus: http.StatusForbidden,
		Message:    "No tienes acceso a la sede seleccionada.",
	},
	CodeUserInactive: {
		HTTPStatus: http.StatusUnauthorized,
		Message:    "El usuario se encuentra inactivo. Contacte al Dueño.",
	},
	CodeSessionRevoked: {
		HTTPStatus: http.StatusUnauthorized,
		Message:    "La sesión ha sido revocada. Inicie sesión nuevamente.",
	},
	CodePasswordChangeRequired: {
		HTTPStatus: http.StatusForbidden,
		Message:    "Debe cambiar su contraseña antes de continuar.",
	},
	CodeTokenReused: {
		HTTPStatus: http.StatusUnauthorized,
		Message:    "Se detectó un intento de reutilización de token. Sesión invalidada por seguridad.",
	},
	CodeInvalidOrigin: {
		HTTPStatus: http.StatusForbidden,
		Message:    "Origen de petición no autorizado.",
	},
	CodeTooManyRequests: {
		HTTPStatus: http.StatusTooManyRequests,
		Message:    "Demasiados intentos. Por favor espere unos momentos.",
	},
	CodeInsufficientStock: {
		HTTPStatus: http.StatusUnprocessableEntity,
		Message:    "Stock insuficiente para completar la salida.",
	},
	CodeNegativeStockForbidden: {
		HTTPStatus: http.StatusForbidden,
		Message:    "No tienes autorización para registrar salidas sin stock disponible.",
	},
	CodeCostAlreadyCompleted: {
		HTTPStatus: http.StatusConflict,
		Message:    "El costo unitario de esta línea ya fue completado previamente.",
	},
	CodeCostCompletionForbidden: {
		HTTPStatus: http.StatusForbidden,
		Message:    "Solo el Dueño o Administrativo pueden completar costos pendientes.",
	},
	CodeCostAdjustmentForbidden: {
		HTTPStatus: http.StatusForbidden,
		Message:    "Solo el Dueño o Administrativo pueden ajustar costos.",
	},
	CodeCostNotCompletable: {
		HTTPStatus: http.StatusUnprocessableEntity,
		Message:    "La línea no corresponde a un ingreso o apertura con costo pendiente.",
	},
	CodeTransferAlreadyProcessed: {
		HTTPStatus: http.StatusConflict,
		Message:    "La transferencia ya fue procesada o anulada por otro usuario.",
	},
	CodeIdempotencyHashMismatch: {
		HTTPStatus: http.StatusConflict,
		Message:    "La clave de idempotencia fue reutilizada con una petición distinta.",
	},
	CodeNotFound: {
		HTTPStatus: http.StatusNotFound,
		Message:    "El recurso solicitado no fue encontrado.",
	},
	CodeDatabaseError: {
		HTTPStatus: http.StatusInternalServerError,
		Message:    "Error de comunicación con la base de datos.",
	},
	CodeCannotDeactivateLastOwner: {
		HTTPStatus: http.StatusConflict,
		Message:    "No se puede desactivar al único dueño activo del sistema.",
	},
	CodeCannotChangeRoleLastOwner: {
		HTTPStatus: http.StatusConflict,
		Message:    "No se puede cambiar el rol al único dueño activo del sistema.",
	},
	CodeEmailAlreadyExists: {
		HTTPStatus: http.StatusConflict,
		Message:    "Ya existe un usuario registrado con este correo electrónico.",
	},
	CodeWarehouseCodeAlreadyExists: {
		HTTPStatus: http.StatusConflict,
		Message:    "Ya existe una sede registrada con este código.",
	},
	CodeConflict: {
		HTTPStatus: http.StatusConflict,
		Message:    "Conflicto con el estado actual del recurso.",
	},
	CodeVariantHasMovements: {
		HTTPStatus: http.StatusConflict,
		Message:    "No se pueden modificar los atributos de una variante que ya posee movimientos históricos.",
	},
	CodeEnumOptionInUse: {
		HTTPStatus: http.StatusConflict,
		Message:    "La opción de enumeración no puede ser eliminada o modificada porque está en uso por una o más variantes.",
	},
	CodeProductTypeNotFound: {
		HTTPStatus: http.StatusNotFound,
		Message:    "El tipo de producto solicitado no existe.",
	},
	CodeProductNotFound: {
		HTTPStatus: http.StatusNotFound,
		Message:    "El producto solicitado no existe.",
	},
	CodeVariantNotFound: {
		HTTPStatus: http.StatusNotFound,
		Message:    "La variante solicitada no existe.",
	},
	CodeDuplicateVariant: {
		HTTPStatus: http.StatusConflict,
		Message:    "Ya existe una variante con la misma clave canónica de atributos para este tipo de producto.",
	},
	CodeCannotDeactivateWithActiveVariants: {
		HTTPStatus: http.StatusConflict,
		Message:    "No se puede desactivar un producto que posee variantes activas.",
	},
	CodeCannotDeactivateWithActiveProducts: {
		HTTPStatus: http.StatusConflict,
		Message:    "No se puede desactivar un tipo de producto con productos activos asociados.",
	},
}

func New(code Code) *DomainError {
	def, ok := catalog[code]
	if !ok {
		def = catalog[CodeInternalError]
	}
	return &DomainError{
		Code:       code,
		HTTPStatus: def.HTTPStatus,
		Message:    def.Message,
	}
}

func NewWithMessage(code Code, message string) *DomainError {
	err := New(code)
	if message != "" {
		err.Message = message
	}
	return err
}
