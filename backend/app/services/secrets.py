"""Enkripsi kredensial integrasi per tenant (envelope AES-256-GCM).

KEK berasal dari env DopBase `EDULINK_INTEGRATION_KEK` (base64 32 byte).
Format ciphertext: `v1:<key_id>:<b64 nonce>:<b64 ciphertext+tag>`.
AAD mengikat ciphertext ke organization + provider + environment.
"""
from __future__ import annotations

import base64
import os
from typing import Any, cast

from cryptography.hazmat.primitives.ciphers.aead import AESGCM as _AESGCM

_AESGCM: Any = _AESGCM

from app.core.config import settings

PREFIX = "v1"


def _kek() -> bytes:
    raw = settings().integration_kek.strip()
    if not raw:
        raise RuntimeError("EDULINK_INTEGRATION_KEK belum di-set (DopBase)")
    try:
        key = base64.b64decode(raw)
    except Exception as exc:  # noqa: BLE001
        raise RuntimeError("EDULINK_INTEGRATION_KEK bukan base64 valid") from exc
    if len(key) != 32:
        raise RuntimeError("EDULINK_INTEGRATION_KEK harus 32 byte")
    return key


def aad(organization_id: str, provider: str, environment: str) -> bytes:
    return f"{organization_id}|{provider}|{environment}".encode()


def encrypt_secret(plaintext: str, organization_id: str, provider: str, environment: str) -> str:
    nonce = os.urandom(12)
    ct = _AESGCM(_kek()).encrypt(nonce, plaintext.encode(), aad(organization_id, provider, environment))
    def b64(b: bytes) -> str:
        return base64.urlsafe_b64encode(b).decode()
    return f"{PREFIX}:{settings().integration_kek_id}:{b64(nonce)}:{b64(ct)}"


def decrypt_secret(token: str, organization_id: str, provider: str, environment: str) -> str:
    parts = token.split(":")
    if len(parts) != 4 or parts[0] != PREFIX:
        raise ValueError("format ciphertext tidak dikenal")
    _, _key_id, nonce_b64, ct_b64 = parts
    nonce = base64.urlsafe_b64decode(nonce_b64)
    ct = base64.urlsafe_b64decode(ct_b64)
    return str(_AESGCM(_kek()).decrypt(nonce, ct, aad(organization_id, provider, environment)).decode())
