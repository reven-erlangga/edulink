"""Shared kernel — structured logging (plans/33 §8.5)."""
from __future__ import annotations

import logging
from contextvars import ContextVar
from typing import Any

import structlog

from app.core.pii import mask_payload, mask_text

request_id_var: ContextVar[str] = ContextVar("edulink_request_id", default="-")
trace_id_var: ContextVar[str] = ContextVar("edulink_trace_id", default="-")
span_id_var: ContextVar[str] = ContextVar("edulink_span_id", default="-")
tenant_id_var: ContextVar[str] = ContextVar("edulink_tenant_id", default="-")
school_id_var: ContextVar[str] = ContextVar("edulink_school_id", default="-")


def bind_log_context(*, request_id: str | None = None, tenant_id: str | None = None, school_id: str | None = None) -> None:
    if request_id:
        request_id_var.set(str(request_id))
    if tenant_id:
        tenant_id_var.set(str(tenant_id))
    if school_id:
        school_id_var.set(str(school_id))


def _trace_context() -> tuple[str, str]:
    try:
        from opentelemetry import trace

        span = trace.get_current_span()
        ctx = span.get_span_context()
        if ctx and ctx.is_valid:
            return format(ctx.trace_id, "032x"), format(ctx.span_id, "016x")
    except Exception:
        pass
    return trace_id_var.get(), span_id_var.get()


def add_context_processor(_logger: Any, _method: str, event_dict: dict[str, Any]) -> dict[str, Any]:
    trace_id, span_id = _trace_context()
    event_dict.setdefault("request_id", request_id_var.get())
    event_dict.setdefault("trace_id", trace_id)
    event_dict.setdefault("span_id", span_id)
    tenant_id = tenant_id_var.get()
    if tenant_id != "-":
        event_dict.setdefault("tenant_id", tenant_id)
    school_id = school_id_var.get()
    if school_id != "-":
        event_dict.setdefault("school_id", school_id)
    return event_dict


def mask_pii_processor(_logger: Any, _method: str, event_dict: dict[str, Any]) -> dict[str, Any]:
    masked = mask_payload(event_dict)
    if isinstance(masked, dict):
        return masked
    return {"event": mask_text(str(masked))}


def configure_logging(*, json_logs: bool = True, level: str = "INFO") -> None:
    logging.basicConfig(level=getattr(logging, level.upper(), logging.INFO), format="%(message)s")
    processors: list[Any] = [
        structlog.contextvars.merge_contextvars,
        structlog.processors.add_log_level,
        structlog.processors.TimeStamper(fmt="iso", utc=True),
        add_context_processor,
        mask_pii_processor,
    ]
    processors.append(structlog.processors.JSONRenderer() if json_logs else structlog.dev.ConsoleRenderer())
    structlog.configure(
        processors=processors,
        wrapper_class=structlog.make_filtering_bound_logger(getattr(logging, level.upper(), logging.INFO)),
        logger_factory=structlog.stdlib.LoggerFactory(),
        cache_logger_on_first_use=True,
    )


def get_logger(name: str | None = None) -> Any:
    return structlog.get_logger(name)
