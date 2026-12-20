"""Shared kernel — unified application errors (plans/33 §6.3)."""
from __future__ import annotations

from dataclasses import dataclass, field
from enum import StrEnum
from typing import Any, Mapping


class ErrorCategory(StrEnum):
    VALIDATION = "validation"
    AUTHENTICATION = "authentication"
    AUTHORIZATION = "authorization"
    NOT_FOUND = "not_found"
    CONFLICT = "conflict"
    PRECONDITION = "precondition"
    RATE_LIMIT = "rate_limit"
    EXTERNAL = "external"
    INTERNAL = "internal"


_HTTP_STATUS: dict[ErrorCategory, int] = {
    ErrorCategory.VALIDATION: 400,
    ErrorCategory.AUTHENTICATION: 401,
    ErrorCategory.AUTHORIZATION: 403,
    ErrorCategory.NOT_FOUND: 404,
    ErrorCategory.CONFLICT: 409,
    ErrorCategory.PRECONDITION: 412,
    ErrorCategory.RATE_LIMIT: 429,
    ErrorCategory.EXTERNAL: 502,
    ErrorCategory.INTERNAL: 500,
}


@dataclass
class AppError(Exception):
    """Error bisnis dengan code stabil untuk GraphQL dan HTTP.

    Pesan harus aman untuk pengguna akhir: tidak berisi stack trace, SQL,
    secret, atau PII. Detail tambahan harus sudah disanitasi pemanggil.
    """

    code: str
    message: str
    category: ErrorCategory = ErrorCategory.INTERNAL
    details: Mapping[str, Any] = field(default_factory=dict)

    def __post_init__(self) -> None:
        Exception.__init__(self, self.message)

    @property
    def http_status(self) -> int:
        return _HTTP_STATUS.get(self.category, 500)

    def to_graphql_extensions(self) -> dict[str, Any]:
        out: dict[str, Any] = {"code": self.code, "category": str(self.category)}
        out.update(dict(self.details))
        return out

    def to_graphql_error(self):  # type: ignore[no-untyped-def]
        from graphql import GraphQLError

        return GraphQLError(self.message, extensions=self.to_graphql_extensions())

    def to_http_detail(self) -> dict[str, Any]:
        return {"code": self.code, "message": self.message, "category": str(self.category), **dict(self.details)}


def validation_error(message: str, *, code: str = "BAD_REQUEST", **details: Any) -> AppError:
    return AppError(code=code, message=message, category=ErrorCategory.VALIDATION, details=details)


def not_found(message: str = "Data tidak ditemukan", *, code: str = "NOT_FOUND", **details: Any) -> AppError:
    return AppError(code=code, message=message, category=ErrorCategory.NOT_FOUND, details=details)


def permission_denied(message: str = "Akses ditolak", *, code: str = "PERMISSION_DENIED", **details: Any) -> AppError:
    return AppError(code=code, message=message, category=ErrorCategory.AUTHORIZATION, details=details)


def precondition_failed(message: str, *, code: str = "PRECONDITION_FAILED", **details: Any) -> AppError:
    return AppError(code=code, message=message, category=ErrorCategory.PRECONDITION, details=details)


def conflict(message: str, *, code: str = "CONFLICT", **details: Any) -> AppError:
    return AppError(code=code, message=message, category=ErrorCategory.CONFLICT, details=details)
