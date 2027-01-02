"""Dual-run / shadow compare helpers for the strangler migration (plans/35 Phase 6).

During cutover a critical resolver can run its legacy and gateway paths and log
only structural mismatches (field paths/types), never values or error messages,
so PII cannot leak into logs.
"""
from __future__ import annotations

import logging
from collections.abc import Awaitable, Callable, Mapping
from dataclasses import dataclass
from typing import Any

logger = logging.getLogger("edulink.gateway.shadow")


@dataclass(frozen=True)
class ShadowCompareResult:
    name: str
    legacy_ok: bool
    gateway_ok: bool
    equal: bool
    mismatches: tuple[str, ...] = ()


def _normalize(value: Any) -> Any:
    if isinstance(value, Mapping):
        return {str(k): _normalize(v) for k, v in sorted(value.items(), key=lambda kv: str(kv[0]))}
    if isinstance(value, (list, tuple)):
        return [_normalize(v) for v in value]
    if isinstance(value, (str, int, float, bool)) or value is None:
        return value
    return str(value)


def _diff_paths(legacy: Any, gateway: Any, prefix: str = "") -> list[str]:
    """Compare normalized values and return only structural mismatch paths."""
    if type(legacy) is not type(gateway):
        return [prefix or "$"]
    if isinstance(legacy, Mapping):
        out: list[str] = []
        keys = sorted(set(legacy) | set(gateway), key=str)
        for key in keys:
            path = f"{prefix}.{key}" if prefix else str(key)
            if key not in legacy or key not in gateway:
                out.append(path)
            else:
                out.extend(_diff_paths(legacy[key], gateway[key], path))
        return out
    if isinstance(legacy, list):
        if len(legacy) != len(gateway):
            return [prefix or "$"]
        out = []
        for idx, (a, b) in enumerate(zip(legacy, gateway, strict=True)):
            out.extend(_diff_paths(a, b, f"{prefix}[{idx}]"))
        return out
    if legacy != gateway:
        return [prefix or "$"]
    return []


async def shadow_compare(
    name: str,
    legacy: Callable[[], Awaitable[Any]],
    gateway: Callable[[], Awaitable[Any]],
    *,
    log: logging.Logger | None = None,
) -> ShadowCompareResult:
    """Run both paths, compare normalized results, and log only field paths."""
    logger_ = log or logger
    legacy_ok = gateway_ok = False
    legacy_value: Any = None
    gateway_value: Any = None
    try:
        legacy_value = await legacy()
        legacy_ok = True
    except Exception as exc:  # noqa: BLE001 — shadow must never break the primary path
        logger_.warning("shadow compare %s legacy error=%s", name, type(exc).__name__)
    try:
        gateway_value = await gateway()
        gateway_ok = True
    except Exception as exc:  # noqa: BLE001
        logger_.warning("shadow compare %s gateway error=%s", name, type(exc).__name__)

    mismatches: list[str] = []
    if not legacy_ok:
        mismatches.append("legacy_error")
    if not gateway_ok:
        mismatches.append("gateway_error")
    if legacy_ok and gateway_ok:
        mismatches.extend(_diff_paths(_normalize(legacy_value), _normalize(gateway_value)))

    equal = not mismatches
    if not equal:
        logger_.warning(
            "shadow compare mismatch name=%s fields=%s legacy_ok=%s gateway_ok=%s",
            name,
            ",".join(mismatches[:20]),
            legacy_ok,
            gateway_ok,
        )
    else:
        logger_.debug("shadow compare equal name=%s", name)
    return ShadowCompareResult(
        name=name,
        legacy_ok=legacy_ok,
        gateway_ok=gateway_ok,
        equal=equal,
        mismatches=tuple(mismatches[:20]),
    )
