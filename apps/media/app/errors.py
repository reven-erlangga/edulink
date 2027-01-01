from __future__ import annotations


class ApiError(Exception):
    def __init__(self, status: int, code: str, message: str) -> None:
        super().__init__(message)
        self.status = status
        self.code = code
        self.message = message

    def to_dict(self) -> dict:
        return {"error": {"code": self.code, "message": self.message}}


def validation(message: str = "data tidak valid") -> ApiError:
    return ApiError(400, "VALIDATION_FAILED", message)


def bad_request(message: str = "permintaan tidak valid") -> ApiError:
    return ApiError(400, "BAD_REQUEST", message)


def unauthorized(message: str = "token autentikasi tidak valid atau kedaluwarsa") -> ApiError:
    return ApiError(401, "UNAUTHORIZED", message)


def forbidden(message: str = "akses ditolak", code: str = "PERMISSION_DENIED") -> ApiError:
    return ApiError(403, code, message)


def not_found(message: str = "data tidak ditemukan") -> ApiError:
    return ApiError(404, "NOT_FOUND", message)


def conflict(message: str = "data bertentangan") -> ApiError:
    return ApiError(409, "CONFLICT", message)


def precondition(message: str = "prasyarat belum terpenuhi") -> ApiError:
    return ApiError(412, "PRECONDITION_FAILED", message)


def payload_too_large(message: str = "ukuran file melebihi batas") -> ApiError:
    return ApiError(413, "PAYLOAD_TOO_LARGE", message)


def service_unavailable(message: str = "layanan pendukung tidak tersedia") -> ApiError:
    return ApiError(503, "SERVICE_UNAVAILABLE", message)
