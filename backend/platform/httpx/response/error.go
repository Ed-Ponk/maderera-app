package response

import (
	"errors"
	"net/http"

	apperrors "maderera/backend/platform/errors"
)

type ErrorEnvelope struct {
	Error ErrorPayload `json:"error"`
}

type ErrorPayload struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
}

func Error(w http.ResponseWriter, r *http.Request, err error) {
	requestID, _ := r.Context().Value("request_id").(string)

	var domainErr *apperrors.DomainError
	if errors.As(err, &domainErr) {
		JSON(w, domainErr.HTTPStatus, ErrorEnvelope{
			Error: ErrorPayload{
				Code:      string(domainErr.Code),
				Message:   domainErr.Message,
				RequestID: requestID,
				Details:   domainErr.Details,
			},
		})
		return
	}

	// Error desconocido -> 500 internal_error
	defaultErr := apperrors.New(apperrors.CodeInternalError)
	JSON(w, defaultErr.HTTPStatus, ErrorEnvelope{
		Error: ErrorPayload{
			Code:      string(defaultErr.Code),
			Message:   defaultErr.Message,
			RequestID: requestID,
		},
	})
}
