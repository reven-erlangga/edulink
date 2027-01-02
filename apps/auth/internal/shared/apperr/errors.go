// Package apperr defines transport-agnostic application errors shared by
// auth usecases and the HTTP layer.
package apperr

import "fmt"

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

// Common auth error constructors.
func BadCredentials() *Error {
	return New(401, "BAD_CREDENTIALS", "email atau password salah")
}

func AccountDisabled() *Error {
	return New(403, "ACCOUNT_DISABLED", "akun dinonaktifkan, hubungi admin sekolah")
}

func AccountLocked() *Error {
	return New(423, "ACCOUNT_LOCKED", "akun terkunci sementara karena terlalu banyak percobaan gagal")
}

func RateLimited() *Error {
	return New(429, "RATE_LIMITED", "terlalu banyak percobaan gagal, coba lagi 15 menit")
}

func RoleNotAllowed() *Error {
	return New(403, "ROLE_NOT_ALLOWED", "akun tidak memiliki role yang diminta")
}

func Validation(message string) *Error {
	return New(400, "VALIDATION_FAILED", message)
}

func Unauthorized(message string) *Error {
	if message == "" {
		message = "autentikasi diperlukan"
	}
	return New(401, "UNAUTHORIZED", message)
}

func TokenInvalid() *Error {
	return New(401, "TOKEN_INVALID", "token autentikasi tidak valid atau sudah dicabut")
}

func TokenRequired() *Error {
	return New(401, "TOKEN_INVALID", "refresh token tidak valid atau sudah dicabut")
}

func PermissionDenied(message string) *Error {
	if message == "" {
		message = "anda tidak memiliki izin untuk aksi ini"
	}
	return New(403, "PERMISSION_DENIED", message)
}

func Conflict(message string) *Error {
	if message == "" {
		message = "data sudah terdaftar"
	}
	return New(409, "CONFLICT", message)
}

func NotFound(message string) *Error {
	if message == "" {
		message = "data tidak ditemukan"
	}
	return New(404, "NOT_FOUND", message)
}

func InvalidInvitation(message string) *Error {
	if message == "" {
		message = "undangan tidak valid"
	}
	return New(400, "INVITATION_INVALID", message)
}

func InvalidActivation(message string) *Error {
	if message == "" {
		message = "kode aktivasi tidak valid"
	}
	return New(400, "ACTIVATION_INVALID", message)
}

func HydraUnavailable(message string) *Error {
	return New(502, "HYDRA_UNAVAILABLE", message)
}

func LogoutFailed(message string) *Error {
	return New(502, "LOGOUT_FAILED", message)
}

func ResetTokenInvalid() *Error {
	return New(400, "RESET_TOKEN_INVALID", "token reset password tidak valid atau sudah kedaluwarsa")
}

func PasswordResetUnavailable(message string) *Error {
	return New(503, "PASSWORD_RESET_UNAVAILABLE", message)
}

// ResetRateLimited is returned when forgot-password exceeds its per-IP or
// per-account request budget. The code stays RATE_LIMITED for client parity.
func ResetRateLimited() *Error {
	return New(429, "RATE_LIMITED", "terlalu banyak permintaan reset password, coba lagi nanti")
}
