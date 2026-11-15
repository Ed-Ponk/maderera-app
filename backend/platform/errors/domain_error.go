package apperrors

import "fmt"

type DomainError struct {
	Code       Code
	HTTPStatus int
	Message    string
	Details    map[string]any
	Cause      error
}

func (e *DomainError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func (e *DomainError) WithCause(err error) *DomainError {
	e.Cause = err
	return e
}

func (e *DomainError) WithDetails(details map[string]any) *DomainError {
	e.Details = details
	return e
}
