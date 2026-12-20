"""Token QR dinamis presensi (plans/31 §6.3) — HMAC per bucket waktu, pure logic."""
from __future__ import annotations

import base64
import hashlib
import hmac
import re
import secrets
import time
from datetime import datetime, timezone

TOKEN_PREFIX = "v1"


def new_qr_secret() -> str:
    """Rahasia sesi (disimpan di DB, tidak pernah dikirim ke klien)."""
    return secrets.token_urlsafe(32)


def _b64url(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).decode("ascii").rstrip("=")


def bucket_for(now_ts: float, rotation_seconds: int) -> int:
    if rotation_seconds <= 0:
        raise ValueError("rotation_seconds harus > 0")
    return int(now_ts // rotation_seconds)


def _signature(session_id: str, secret: str, bucket: int) -> str:
    msg = f"{TOKEN_PREFIX}|{session_id}|{bucket}".encode("utf-8")
    digest = hmac.new(secret.encode("utf-8"), msg, hashlib.sha256).digest()
    return _b64url(digest[:16])


def make_qr_token(session_id: str, secret: str, bucket: int) -> str:
    """Payload QR: ``v1|<sessionId>|<bucket>|<hmac>`` (≤ ~80 char, tanpa PII)."""
    return f"{TOKEN_PREFIX}|{session_id}|{bucket}|{_signature(session_id, secret, bucket)}"


def token_expires_at(
    now_ts: float, rotation_seconds: int, grace_buckets: int = 1
) -> datetime:
    """Akhir masa berlaku token yang diterbitkan pada bucket sekarang (UTC)."""
    current = bucket_for(now_ts, rotation_seconds)
    expires_epoch = (current + max(0, grace_buckets) + 1) * rotation_seconds
    return datetime.fromtimestamp(expires_epoch, tz=timezone.utc)


def verify_qr_token(
    token: str | None,
    session_id: str,
    secret: str | None,
    *,
    now_ts: float | None = None,
    rotation_seconds: int = 20,
    grace_buckets: int = 1,
) -> tuple[bool, str]:
    """Return (ok, reason): reason OK | QR_INVALID | QR_EXPIRED."""
    if not token or not secret or rotation_seconds <= 0:
        return False, "QR_INVALID"
    parts = (token or "").strip().split("|")
    if len(parts) != 4 or parts[0] != TOKEN_PREFIX:
        return False, "QR_INVALID"
    _, tok_session, bucket_raw, sig = parts
    if not re.fullmatch(r"-?\d{1,12}", bucket_raw or ""):
        return False, "QR_INVALID"
    bucket = int(bucket_raw)
    if tok_session != session_id:
        return False, "QR_INVALID"
    expected = _signature(session_id, secret, bucket)
    if not hmac.compare_digest(sig, expected):
        return False, "QR_INVALID"
    current = bucket_for(time.time() if now_ts is None else now_ts, rotation_seconds)
    grace = max(0, int(grace_buckets))
    if bucket < current - grace or bucket > current + grace:
        return False, "QR_EXPIRED"
    return True, "OK"


def parse_qr_token(token: str | None) -> tuple[str | None, int | None]:
    """Ambil (sessionId, bucket) dari payload QR; None bila format rusak."""
    parts = (token or "").strip().split("|")
    if len(parts) != 4 or parts[0] != TOKEN_PREFIX:
        return None, None
    if not re.fullmatch(r"-?\d{1,12}", parts[2] or ""):
        return None, None
    return parts[1], int(parts[2])
