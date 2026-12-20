"""Unit test auth & tenancy slice A — pure unit (tanpa DB).

Verifikasi (plans/10 §10.3, §10.8 + plans/21 R7):
- normalisasi identifier (email/NIS/HP)
- klasifikasi identifier_kind
- normalisasi phone
- lockout helpers (pure, threshold via arg — bukan hardcode, plans/17)
- password policy minimal
- JWT verify_access (valid/expired/typ salah)
- _hash stabil

Jalankan: `python -m pytest tests/test_auth_identifiers.py -q`
"""
from __future__ import annotations

from datetime import UTC, datetime, timedelta

import pytest
from jose import jwt

from app.core.config import settings
from app.domains.tenant.services import auth as auth_mod

# --- normalize_identifier -------------------------------------------------


def test_normalize_identifier_email_lower_and_strip():
    assert auth_mod.normalize_identifier("  Owner@Yadika.Sch.ID  ") == "owner@yadika.sch.id"


def test_normalize_identifier_nis_upper_and_strip():
    # NIS tidak case-sensitive di input — simpan banding upper
    assert auth_mod.normalize_identifier("  s12345 ") == "S12345"


def test_normalize_identifier_empty_raises():
    with pytest.raises(ValueError):
        auth_mod.normalize_identifier("   ")


# --- identifier_kind ------------------------------------------------------


def test_identifier_kind_email():
    assert auth_mod.identifier_kind("guru@sekolah.id") == "email"


def test_identifier_kind_phone():
    assert auth_mod.identifier_kind("081234567890") == "phone"
    assert auth_mod.identifier_kind("+62812-3456-7890") == "phone"


def test_identifier_kind_nis():
    assert auth_mod.identifier_kind("S12345") == "nis"
    assert auth_mod.identifier_kind("2024001") == "nis"


# --- normalize_phone ------------------------------------------------------


def test_normalize_phone_strip_separators():
    assert auth_mod.normalize_phone("0812-3456 7890") == "081234567890"
    assert auth_mod.normalize_phone("+62 812.3456.7890") == "+6281234567890"


# --- lockout helpers (pure, threshold di-pass caller dari config) ----------


def test_should_lock_at_threshold():
    assert auth_mod.should_lock(9, 10) is False
    assert auth_mod.should_lock(10, 10) is True
    assert auth_mod.should_lock(11, 10) is True


def test_is_locked_future_vs_past():
    assert auth_mod.is_locked(datetime.now(UTC) + timedelta(minutes=5)) is True
    assert auth_mod.is_locked(datetime.now(UTC) - timedelta(minutes=1)) is False
    assert auth_mod.is_locked(None) is False


# --- password policy ------------------------------------------------------


def test_password_policy_min_length():
    ok, _ = auth_mod.password_meets_policy("abcdefgh")
    assert ok is True
    ok, msg = auth_mod.password_meets_policy("pendek")
    assert ok is False and msg


# --- _hash ----------------------------------------------------------------


def test_hash_stable_and_unique():
    assert auth_mod._hash("abc") == auth_mod._hash("abc")
    assert auth_mod._hash("abc") != auth_mod._hash("abd")
    assert len(auth_mod._hash("abc")) == 64  # sha256 hex


# --- verify_access --------------------------------------------------------


def _encode(payload: dict) -> str:
    return jwt.encode(payload, settings().jwt_secret, algorithm="HS256")


def test_verify_access_valid():
    now = int(datetime.now(UTC).timestamp())
    token = _encode({
        "typ": "access", "sub": "u1", "org": "o1",
        "iat": now, "exp": now + 900, "iss": "edulink",
    })
    payload = auth_mod.verify_access(token)
    assert payload["sub"] == "u1" and payload["org"] == "o1"


def test_verify_access_wrong_typ_rejected():
    now = int(datetime.now(UTC).timestamp())
    token = _encode({
        "typ": "refresh", "sub": "u1", "org": "o1",
        "iat": now, "exp": now + 900, "iss": "edulink",
    })
    with pytest.raises(auth_mod.AuthError) as e:
        auth_mod.verify_access(token)
    assert e.value.code == "TOKEN_INVALID"


def test_verify_access_expired():
    past = int((datetime.now(UTC) - timedelta(hours=1)).timestamp())
    token = _encode({
        "typ": "access", "sub": "u1", "org": "o1",
        "iat": past - 900, "exp": past, "iss": "edulink",
    })
    with pytest.raises(auth_mod.AuthError) as e:
        auth_mod.verify_access(token)
    assert e.value.code == "TOKEN_EXPIRED"


def test_verify_access_garbage():
    with pytest.raises(auth_mod.AuthError):
        auth_mod.verify_access("bukan-token")
