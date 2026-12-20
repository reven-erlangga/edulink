"""Unit test verifikasi token Hydra (plans/30 §5.4) — tanpa DB/docker.

Introspection di-monkeypatch; yang diuji: normalisasi klaim (top-level dan
nested session), penolakan token nonaktif/kedaluwarsa/salah issuer/audiens,
cache ≤30 detik, dan deteksi token legacy HS256.
"""
from __future__ import annotations

import base64
import json
import time

import pytest

from app.domains.tenant.services import hydra_auth
from app.domains.tenant.services.auth import AuthError


@pytest.fixture(autouse=True)
def _clear_cache():
    hydra_auth._cache.clear()
    yield
    hydra_auth._cache.clear()


def _jwt(payload: dict) -> str:
    def enc(obj: dict) -> str:
        return base64.urlsafe_b64encode(json.dumps(obj).encode()).decode().rstrip("=")

    return f"{enc({'alg': 'HS256', 'typ': 'JWT'})}.{enc(payload)}.sig"


def _active(**over):
    base = {
        "active": True,
        "sub": "user-1",
        "iss": "http://localhost:4444/",
        "aud": "https://api.edulink.id",
        "exp": int(time.time()) + 900,
        "org_id": "org-1",
        "tenant": "yadika",
        "username": "owner@yadika.sch.id",
    }
    base.update(over)
    return base


def test_legacy_jwt_detected():
    assert hydra_auth.looks_like_legacy_jwt(_jwt({"iss": "edulink", "sub": "u"})) is True
    assert hydra_auth.looks_like_legacy_jwt(_jwt({"iss": "http://localhost:4444/"})) is False
    assert hydra_auth.looks_like_legacy_jwt("ory_at_opaque_token") is False
    assert hydra_auth.looks_like_legacy_jwt("bukan-token") is False


def test_verify_top_level_claims(monkeypatch):
    monkeypatch.setattr(hydra_auth, "_introspect", lambda token: _active())
    claims = hydra_auth.verify_hydra_token("tok-1")
    assert claims == {
        "sub": "user-1",
        "org_id": "org-1",
        "tenant": "yadika",
        "email": "owner@yadika.sch.id",
    }


def test_verify_nested_session_claims(monkeypatch):
    payload = _active()
    del payload["org_id"], payload["tenant"]
    payload["session"] = {"edulink_org_id": "org-9", "edulink_tenant": "yapink"}
    monkeypatch.setattr(hydra_auth, "_introspect", lambda token: payload)
    claims = hydra_auth.verify_hydra_token("tok-2")
    assert claims["org_id"] == "org-9"
    assert claims["tenant"] == "yapink"


def test_inactive_rejected(monkeypatch):
    monkeypatch.setattr(hydra_auth, "_introspect", lambda token: {"active": False})
    with pytest.raises(AuthError) as exc:
        hydra_auth.verify_hydra_token("tok-3")
    assert exc.value.code == "TOKEN_INVALID"


def test_expired_rejected(monkeypatch):
    monkeypatch.setattr(hydra_auth, "_introspect", lambda token: _active(exp=int(time.time()) - 10))
    with pytest.raises(AuthError) as exc:
        hydra_auth.verify_hydra_token("tok-4")
    assert exc.value.code == "TOKEN_EXPIRED"


def test_wrong_issuer_rejected(monkeypatch):
    monkeypatch.setattr(hydra_auth, "_introspect", lambda token: _active(iss="https://jahat.example/"))
    with pytest.raises(AuthError) as exc:
        hydra_auth.verify_hydra_token("tok-5")
    assert exc.value.code == "TOKEN_INVALID"


def test_wrong_audience_rejected(monkeypatch):
    monkeypatch.setattr(hydra_auth, "_introspect", lambda token: _active(aud="https://lain.example"))
    with pytest.raises(AuthError) as exc:
        hydra_auth.verify_hydra_token("tok-6")
    assert exc.value.code == "TOKEN_INVALID"


def test_cache_avoids_second_introspection(monkeypatch):
    calls = {"n": 0}

    def fake(token: str) -> dict:
        calls["n"] += 1
        return _active()

    monkeypatch.setattr(hydra_auth, "_introspect", fake)
    hydra_auth.verify_hydra_token("tok-7")
    hydra_auth.verify_hydra_token("tok-7")
    assert calls["n"] == 1
