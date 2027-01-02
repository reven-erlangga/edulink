"""Async HTTP client for internal service calls from the GraphQL gateway.

Responsibilities:
- resolve service base URL from settings / injected map;
- forward validated auth + request id + tenant hint headers;
- translate service error envelopes into shared ``AppError``;
- never expose raw service bodies/secrets in errors.
"""
from __future__ import annotations

import uuid
from typing import Any, Mapping

import httpx

from app.core.config import settings
from app.gateway.config import service_base_url
from app.shared.errors import AppError, ErrorCategory

_FORWARDED_HEADERS = (
    "authorization",
    "x-request-id",
    "x-tenant-host",
    "x-forwarded-for",
    "x-real-ip",
    "user-agent",
    "cookie",
)

_STATUS_ERRORS: dict[int, tuple[str, ErrorCategory]] = {
    400: ("BAD_REQUEST", ErrorCategory.VALIDATION),
    401: ("UNAUTHORIZED", ErrorCategory.AUTHENTICATION),
    403: ("PERMISSION_DENIED", ErrorCategory.AUTHORIZATION),
    404: ("NOT_FOUND", ErrorCategory.NOT_FOUND),
    409: ("CONFLICT", ErrorCategory.CONFLICT),
    412: ("PRECONDITION_FAILED", ErrorCategory.PRECONDITION),
    422: ("VALIDATION_FAILED", ErrorCategory.VALIDATION),
    429: ("RATE_LIMITED", ErrorCategory.RATE_LIMIT),
}


def _extract_error(resp: httpx.Response) -> tuple[str, str]:
    """Read the stable error code/message from an upstream JSON error body."""
    try:
        data = resp.json()
    except Exception:  # noqa: BLE001
        return "", ""
    if not isinstance(data, dict):
        return "", ""
    error = data.get("error")
    if isinstance(error, dict):
        return str(error.get("code") or ""), str(error.get("message") or "")
    return str(data.get("code") or data.get("reason") or ""), str(data.get("message") or "")


def _error_for_response(resp: httpx.Response) -> AppError:
    code_raw, message = _extract_error(resp)
    default_code, category = _STATUS_ERRORS.get(
        resp.status_code,
        ("INTERNAL_ERROR" if resp.status_code >= 500 else "BAD_REQUEST", ErrorCategory.EXTERNAL),
    )
    if resp.status_code >= 500:
        category = ErrorCategory.EXTERNAL
    code = (code_raw or default_code).upper()
    return AppError(
        code=code,
        message=message or "Layanan tidak dapat memproses permintaan",
        category=category,
        details={"upstream_status": resp.status_code},
    )


class GatewayClient:
    """Small async client for internal REST service calls.

    ``transport`` and ``base_urls`` are injectable for hermetic unit tests.
    A fresh ``httpx.AsyncClient`` is created per request so callers do not need
    to manage a long-lived connection pool inside per-request GraphQL contexts.
    """

    def __init__(
        self,
        *,
        transport: httpx.AsyncBaseTransport | None = None,
        timeout: float | None = None,
        base_urls: Mapping[str, str] | None = None,
    ) -> None:
        self._transport = transport
        self._timeout = float(timeout if timeout is not None else settings().gateway_timeout_seconds)
        self._base_urls = {k.lower(): v.rstrip("/") for k, v in (base_urls or {}).items()}

    def base_url(self, service: str) -> str:
        return self._base_urls.get(service.lower()) or service_base_url(service)

    def build_headers(
        self,
        *,
        token: str | None = None,
        request_headers: Mapping[str, str] | None = None,
        request_id: str | None = None,
    ) -> dict[str, str]:
        headers: dict[str, str] = {"Accept": "application/json"}
        if request_headers:
            lowered = {k.lower(): v for k, v in request_headers.items()}
            for name in _FORWARDED_HEADERS:
                value = lowered.get(name)
                if value:
                    headers[name] = value
        if request_id:
            headers["x-request-id"] = request_id
        if token:
            headers["authorization"] = f"Bearer {token}"
        headers.setdefault("x-request-id", uuid.uuid4().hex)
        return headers

    async def request(
        self,
        service: str,
        method: str,
        path: str,
        *,
        token: str | None = None,
        request_headers: Mapping[str, str] | None = None,
        request_id: str | None = None,
        json_body: Any = None,
        params: Mapping[str, Any] | None = None,
        data: Mapping[str, Any] | None = None,
        headers: Mapping[str, str] | None = None,
    ) -> Any:
        url = f"{self.base_url(service)}/{path.lstrip('/')}"
        merged = self.build_headers(
            token=token, request_headers=request_headers, request_id=request_id
        )
        if headers:
            merged.update({k: str(v) for k, v in headers.items()})
        try:
            async with httpx.AsyncClient(
                transport=self._transport,
                timeout=self._timeout,
                follow_redirects=False,
            ) as client:
                resp = await client.request(
                    method.upper(),
                    url,
                    headers=merged,
                    json=json_body,
                    params=params,
                    data=data,
                )
        except httpx.HTTPError as exc:
            raise AppError(
                code="SERVICE_UNAVAILABLE",
                message="Layanan sedang tidak tersedia",
                category=ErrorCategory.EXTERNAL,
                details={"service": service, "reason": type(exc).__name__},
            ) from exc
        if resp.status_code >= 400:
            raise _error_for_response(resp)
        if resp.status_code == 204 or not resp.content:
            return None
        content_type = (resp.headers.get("content-type") or "").lower()
        if "json" in content_type:
            return resp.json()
        return resp.text

    async def get_json(self, service: str, path: str, **kwargs: Any) -> Any:
        return await self.request(service, "GET", path, **kwargs)

    async def post_json(self, service: str, path: str, **kwargs: Any) -> Any:
        return await self.request(service, "POST", path, **kwargs)

    async def put_json(self, service: str, path: str, **kwargs: Any) -> Any:
        return await self.request(service, "PUT", path, **kwargs)

    async def delete_json(self, service: str, path: str, **kwargs: Any) -> Any:
        return await self.request(service, "DELETE", path, **kwargs)
