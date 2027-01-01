package apperr

import "net/http"

type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	return e.Code + ": " + e.Message
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func Validation(msg string) *Error {
	if msg == "" {
		msg = "data tidak valid"
	}
	return New(http.StatusBadRequest, "VALIDATION_FAILED", msg)
}

func BadRequest(msg string) *Error {
	if msg == "" {
		msg = "permintaan tidak valid"
	}
	return New(http.StatusBadRequest, "BAD_REQUEST", msg)
}

func Unauthorized(msg string) *Error {
	if msg == "" {
		msg = "token autentikasi wajib diisi"
	}
	return New(http.StatusUnauthorized, "UNAUTHORIZED", msg)
}

func Forbidden(msg string) *Error {
	if msg == "" {
		msg = "akses ditolak"
	}
	return New(http.StatusForbidden, "FORBIDDEN", msg)
}

func PermissionDenied(msg string) *Error {
	if msg == "" {
		msg = "Anda tidak memiliki izin ini"
	}
	return New(http.StatusForbidden, "PERMISSION_DENIED", msg)
}

func NotFound(msg string) *Error {
	if msg == "" {
		msg = "data tidak ditemukan"
	}
	return New(http.StatusNotFound, "NOT_FOUND", msg)
}

func Conflict(msg string) *Error {
	if msg == "" {
		msg = "data bertentangan"
	}
	return New(http.StatusConflict, "CONFLICT", msg)
}

func Internal(msg string) *Error {
	if msg == "" {
		msg = "terjadi kesalahan internal"
	}
	return New(http.StatusInternalServerError, "INTERNAL", msg)
}
