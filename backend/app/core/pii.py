"""PII masking utilities for logs and error messages (plans/11-privacy-compliance.md)."""
from __future__ import annotations

import re
from typing import Any

_EMAIL_RE = re.compile(r"([a-zA-Z0-9_.+-]{1,2})[a-zA-Z0-9_.+-]*@([a-zA-Z0-9-]+\.[a-zA-Z0-9-.]+)")
_NIK_RE = re.compile(r"\b(\d{4})\d{8}(\d{4})\b")
_PHONE_RE = re.compile(r"\b(\+?62|0)8\d{6,11}\b")

SENSITIVE_KEYS = frozenset(
    {
        "email",
        "phone",
        "parent_phone",
        "parent_email",
        "nik",
        "nisn",
        "password",
        "token",
        "refresh_token",
        "access_token",
        "address",
    }
)


def mask_text(value: str) -> str:
    """Mask emails, 16-digit NIKs, and Indonesian phone numbers in free text."""
    masked = _EMAIL_RE.sub(r"\1***@\2", value)
    masked = _NIK_RE.sub(r"\1********\2", masked)
    masked = _PHONE_RE.sub(lambda m: m.group(0)[:4] + "****" + m.group(0)[-2:], masked)
    return masked


def mask_payload(data: Any) -> Any:
    """Recursively mask PII keys and patterns in dicts/lists before logging."""
    if isinstance(data, dict):
        out: dict[str, Any] = {}
        for k, v in data.items():
            if str(k).lower() in SENSITIVE_KEYS:
                out[k] = "[REDACTED]"
            else:
                out[k] = mask_payload(v)
        return out
    if isinstance(data, list):
        return [mask_payload(item) for item in data]
    if isinstance(data, str):
        return mask_text(data)
    return data
