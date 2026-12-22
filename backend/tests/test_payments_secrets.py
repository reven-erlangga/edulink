"""Unit: envelope encryption kredensial tenant + signature webhook Midtrans."""
from __future__ import annotations

import hashlib

import pytest

from app.services.payments import verify_midtrans_signature
from app.services.secrets import decrypt_secret, encrypt_secret


def test_encrypt_decrypt_roundtrip_and_aad_binding():
    token = encrypt_secret("SB-Mid-server-abc123", "org-a", "midtrans", "sandbox")
    assert token.startswith("v1:")
    assert "SB-Mid-server" not in token
    assert decrypt_secret(token, "org-a", "midtrans", "sandbox") == "SB-Mid-server-abc123"
    # AAD terikat tenant/provider/environment — ciphertext tidak bisa dipindah.
    with pytest.raises(Exception):
        decrypt_secret(token, "org-b", "midtrans", "sandbox")
    with pytest.raises(Exception):
        decrypt_secret(token, "org-a", "midtrans", "production")


def test_midtrans_signature_sha512():
    key = "SB-Mid-server-test"
    order_id, status_code, gross = "EDU-123", "200", "50000.00"
    sig = hashlib.sha512(f"{order_id}{status_code}{gross}{key}".encode()).hexdigest()
    assert verify_midtrans_signature(order_id=order_id, status_code=status_code, gross_amount=gross, server_key=key, signature_key=sig)
    assert not verify_midtrans_signature(order_id=order_id, status_code="201", gross_amount=gross, server_key=key, signature_key=sig)
    assert not verify_midtrans_signature(order_id=order_id, status_code=status_code, gross_amount=gross, server_key="other-key", signature_key=sig)


def test_decrypt_rejects_malformed_token():
    from app.services.secrets import decrypt_secret

    with pytest.raises(ValueError):
        decrypt_secret("bukan-format", "org-1", "midtrans", "sandbox")
    with pytest.raises(ValueError):
        decrypt_secret("enc:v1:abc", "org-1", "midtrans", "sandbox")


def test_decrypt_wrong_aad_fails():
    from cryptography.exceptions import InvalidTag

    from app.services.secrets import decrypt_secret, encrypt_secret

    token = encrypt_secret("kunci-rahasia", "org-1", "midtrans", "sandbox")
    with pytest.raises(InvalidTag):
        decrypt_secret(token, "org-lain", "midtrans", "sandbox")


def test_kek_invalid_base64_and_length(monkeypatch):
    import types

    import app.services.secrets as sec

    monkeypatch.setattr(sec, "settings", lambda: types.SimpleNamespace(integration_kek="!!!bukan-base64!!!"))
    with pytest.raises(RuntimeError, match="bukan base64 valid"):
        sec._kek()
    monkeypatch.setattr(sec, "settings", lambda: types.SimpleNamespace(integration_kek="aGVsbG8="))
    with pytest.raises(RuntimeError, match="32 byte"):
        sec._kek()
