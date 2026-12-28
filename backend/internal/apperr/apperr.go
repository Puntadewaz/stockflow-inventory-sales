// Package apperr defines the application error type that every layer returns.
// The HTTP layer maps it to the public error envelope; anything that is not an
// *Error is treated as an internal failure and never shown to clients.
package apperr

import (
	"fmt"
	"net/http"
)

// Error is a client-facing error with a stable, machine-readable Code.
type Error struct {
	Status  int
	Code    string
	Message string
	// Fields holds per-field validation messages (VALIDATION_FAILED only).
	Fields map[string][]string
	// Extra is merged flat into the error object, e.g. sku and available for
	// INSUFFICIENT_STOCK, so the frontend can read them without parsing text.
	Extra map[string]any
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func Validation(fields map[string][]string) *Error {
	return &Error{
		Status:  http.StatusBadRequest,
		Code:    "VALIDATION_FAILED",
		Message: "one or more fields are invalid",
		Fields:  fields,
	}
}

func BadRequest(code, message string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: code, Message: message}
}

func NotFound(resource string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: resource + " not found"}
}

func Conflict(code, message string) *Error {
	return &Error{Status: http.StatusConflict, Code: code, Message: message}
}

// InsufficientStock is returned when a decrement would make stock negative.
func InsufficientStock(sku string, available int) *Error {
	return &Error{
		Status:  http.StatusConflict,
		Code:    "INSUFFICIENT_STOCK",
		Message: fmt.Sprintf("insufficient stock for sku %q: %d available", sku, available),
		Extra:   map[string]any{"sku": sku, "available": available},
	}
}

func Internal() *Error {
	return &Error{Status: http.StatusInternalServerError, Code: "INTERNAL_ERROR", Message: "an unexpected error occurred"}
}
