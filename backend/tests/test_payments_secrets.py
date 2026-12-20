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
