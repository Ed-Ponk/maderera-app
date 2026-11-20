package contract_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "maderera/backend/platform/errors"
	"maderera/backend/platform/httpx/response"
)

// TestContract_MobileErrorEnvelopeAndStatusCodes valida exhaustivamente el contrato HTTP
// de errores para clientes móviles (Android/iOS) y frontend.
// Garantiza que cada Code de dominio se serializa bajo {"error": {...}} y produce
// el código de estado HTTP acordado en la arquitectura.
func TestContract_MobileErrorEnvelopeAndStatusCodes(t *testing.T) {
	expectedStatuses := map[apperrors.Code]int{
		apperrors.CodeInvalidInput:                       http.StatusBadRequest,          // 400
		apperrors.CodeUnauthenticated:                   http.StatusUnauthorized,        // 401
		apperrors.CodeUserInactive:                      http.StatusUnauthorized,        // 401
		apperrors.CodeSessionRevoked:                    http.StatusUnauthorized,        // 401
		apperrors.CodeTokenReused:                       http.StatusUnauthorized,        // 401
		apperrors.CodePermissionDenied:                  http.StatusForbidden,           // 403
		apperrors.CodeWarehouseOutOfScope:               http.StatusForbidden,           // 403
		apperrors.CodePasswordChangeRequired:            http.StatusForbidden,           // 403
		apperrors.CodeInvalidOrigin:                     http.StatusForbidden,           // 403
		apperrors.CodeNotFound:                          http.StatusNotFound,            // 404
		apperrors.CodeProductTypeNotFound:               http.StatusNotFound,            // 404
		apperrors.CodeProductNotFound:                   http.StatusNotFound,            // 404
		apperrors.CodeVariantNotFound:                   http.StatusNotFound,            // 404
		apperrors.CodeConflict:                          http.StatusConflict,            // 409
		apperrors.CodeIdempotencyHashMismatch:           http.StatusConflict,            // 409
		apperrors.CodeTransferAlreadyProcessed:          http.StatusConflict,            // 409
		apperrors.CodeCannotDeactivateLastOwner:         http.StatusConflict,            // 409
		apperrors.CodeCannotChangeRoleLastOwner:         http.StatusConflict,            // 409
		apperrors.CodeEmailAlreadyExists:                http.StatusConflict,            // 409
		apperrors.CodeWarehouseCodeAlreadyExists:        http.StatusConflict,            // 409
		apperrors.CodeVariantHasMovements:               http.StatusConflict,            // 409
		apperrors.CodeEnumOptionInUse:                   http.StatusConflict,            // 409
		apperrors.CodeDuplicateVariant:                  http.StatusConflict,            // 409
		apperrors.CodeCannotDeactivateWithActiveVariants: http.StatusConflict,            // 409
		apperrors.CodeCannotDeactivateWithActiveProducts: http.StatusConflict,            // 409
		apperrors.CodeCostNotCompletable:                 http.StatusUnprocessableEntity, // 422
		apperrors.CodeInvalidUnitCost:                    http.StatusBadRequest,          // 400
		apperrors.CodeCannotCancelReceivedTransfer:      http.StatusConflict,            // 409
		apperrors.CodeInvalidTransition:                  http.StatusConflict,            // 409
		apperrors.CodeCutVolumeExceeded:                  http.StatusUnprocessableEntity, // 422
		apperrors.CodeSameWarehouseTransfer:              http.StatusUnprocessableEntity, // 422
		apperrors.CodeInsufficientStock:                 http.StatusUnprocessableEntity, // 422
		apperrors.CodeTooManyRequests:                   http.StatusTooManyRequests,     // 429
		apperrors.CodeInternalError:                     http.StatusInternalServerError, // 500
		apperrors.CodeDatabaseError:                     http.StatusInternalServerError, // 500
	}

	for code, expectedStatus := range expectedStatuses {
		t.Run(string(code), func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			ctx := context.WithValue(req.Context(), "request_id", "req-test-uuid-1234")
			req = req.WithContext(ctx)

			domainErr := apperrors.New(code)
			response.Error(w, req, domainErr)

			// 1. Validar código de estado HTTP
			if w.Code != expectedStatus {
				t.Fatalf("Code %s: esperaba HTTP %d, obtuvo %d", code, expectedStatus, w.Code)
			}

			// 2. Validar Content-Type
			contentType := w.Header().Get("Content-Type")
			if !strings.HasPrefix(contentType, "application/json") {
				t.Fatalf("Code %s: esperaba Content-Type 'application/json', obtuvo %s", code, contentType)
			}

			// 3. Validar envelope JSON estricto
			var env response.ErrorEnvelope
			if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
				t.Fatalf("Code %s: error deserializando JSON envelope: %v (raw: %s)", code, err, w.Body.String())
			}

			// 4. Validar campos requeridos por clientes móviles
			if env.Error.Code != string(code) {
				t.Errorf("Code %s: error.code esperado '%s', obtuvo '%s'", code, code, env.Error.Code)
			}
			if env.Error.Message == "" {
				t.Errorf("Code %s: error.message no debe ser vacío", code)
			}
			if env.Error.RequestID != "req-test-uuid-1234" {
				t.Errorf("Code %s: error.request_id esperado 'req-test-uuid-1234', obtuvo '%s'", code, env.Error.RequestID)
			}
		})
	}
}

// TestContract_MobileErrorEnvelope_WithDetails valida que los detalles estructurados
// se serialicen correctamente en el campo details para validaciones de formulario en móvil.
func TestContract_MobileErrorEnvelope_WithDetails(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/test", nil)

	domainErr := apperrors.New(apperrors.CodeInvalidInput).WithDetails(map[string]any{
		"field":  "observations",
		"reason": "mandatory for unstocked exits",
	})
	response.Error(w, req, domainErr)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("esperaba HTTP 400, obtuvo %d", w.Code)
	}

	var env response.ErrorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("error deserializando JSON: %v", err)
	}

	if env.Error.Details == nil {
		t.Fatal("esperaba campo details en respuesta de error")
	}
	if env.Error.Details["field"] != "observations" {
		t.Errorf("esperaba details.field = 'observations', obtuvo %v", env.Error.Details["field"])
	}
}

// TestContract_MobileErrorEnvelope_UnknownErrorMasked valida que errores no controlados
// se enmascaren automáticamente como 500 internal_error sin filtrar detalles internos.
func TestContract_MobileErrorEnvelope_UnknownErrorMasked(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)

	unknownErr := errors.New("pq: fatal connection error to 10.0.0.5:5432")
	response.Error(w, req, unknownErr)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("esperaba HTTP 500, obtuvo %d", w.Code)
	}

	var env response.ErrorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("error deserializando JSON: %v", err)
	}

	if env.Error.Code != "internal_error" {
		t.Errorf("esperaba code 'internal_error', obtuvo '%s'", env.Error.Code)
	}
	if env.Error.Message == unknownErr.Error() {
		t.Error("fuga de información: el mensaje de error interno fue expuesto directamente al cliente móvil")
	}
}
