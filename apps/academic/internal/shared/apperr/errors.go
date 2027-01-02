// Package apperr defines transport-agnostic application errors shared by the
// academic feature usecases and transport layers.
package apperr

import (
	"fmt"
	"net/http"
)

// Error carries an HTTP status, stable machine code, and safe message.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// New builds a typed application error.
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// Common academic error constructors.
func Validation(message string) *Error {
	if message == "" {
		message = "data tidak valid"
	}
	return New(http.StatusBadRequest, "VALIDATION_FAILED", message)
}

func BadRequest(message string) *Error {
	if message == "" {
		message = "permintaan tidak valid"
	}
	return New(http.StatusBadRequest, "BAD_REQUEST", message)
}

func Unauthorized(message string) *Error {
	if message == "" {
		message = "token autentikasi wajib diisi"
	}
	return New(http.StatusUnauthorized, "UNAUTHORIZED", message)
}

func Forbidden(message string) *Error {
	if message == "" {
		message = "akses ditolak"
	}
	return New(http.StatusForbidden, "FORBIDDEN", message)
}

func PermissionDenied(message string) *Error {
	if message == "" {
		message = "Akses ditolak — Anda tidak memiliki izin ini"
	}
	return New(http.StatusForbidden, "PERMISSION_DENIED", message)
}

func NotFound(message string) *Error {
	if message == "" {
		message = "data tidak ditemukan"
	}
	return New(http.StatusNotFound, "NOT_FOUND", message)
}

func Conflict(message string) *Error {
	if message == "" {
		message = "data bertentangan"
	}
	return New(http.StatusConflict, "CONFLICT", message)
}

func PreconditionFailed(message string) *Error {
	if message == "" {
		message = "prasyarat belum terpenuhi"
	}
	return New(http.StatusPreconditionFailed, "PRECONDITION_FAILED", message)
}

func Internal(message string) *Error {
	if message == "" {
		message = "terjadi kesalahan internal"
	}
	return New(http.StatusInternalServerError, "INTERNAL", message)
}
