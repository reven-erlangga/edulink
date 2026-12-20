"""Provider payment gateway per tenant — Midtrans Snap (plans/13 §13.4)."""
from __future__ import annotations

from typing import Any

import base64
import hashlib
import hmac

import httpx

from app.core.config import settings


def _base(is_production: bool) -> str:
    s = settings()
    return str(s.midtrans_prod_base if is_production else s.midtrans_sandbox_base)


def _headers(server_key: str) -> dict[str, str]:
    token = base64.b64encode(f"{server_key}:".encode()).decode()
    return {
        "Authorization": f"Basic {token}",
        "Accept": "application/json",
        "Content-Type": "application/json",
    }


async def validate_server_key(server_key: str, is_production: bool) -> tuple[bool, str | None]:
    """Cek kredensial ke Midtrans: key valid → bukan 401."""
    url = f"{_base(is_production)}/v2/edulink-key-check/status"
    try:
        async with httpx.AsyncClient(timeout=12) as client:
            res = await client.get(url, headers=_headers(server_key))
        if res.status_code == 401:
            return False, "Server key ditolak Midtrans (401)"
        if res.status_code in (200, 404):
            return True, None
        return False, f"Midtrans merespons HTTP {res.status_code}"
    except Exception as exc:  # noqa: BLE001
        return False, f"Tidak dapat terhubung ke Midtrans: {type(exc).__name__}"


async def create_snap_transaction(
    *,
    server_key: str,
    is_production: bool,
    order_id: str,
    gross_amount: int,
    customer_name: str,
    item_title: str,
    finish_url: str | None = None,
) -> dict[str, Any]:
    payload: dict[str, Any] = {
        "transaction_details": {"order_id": order_id, "gross_amount": int(gross_amount)},
        "customer_details": {"first_name": (customer_name or "Siswa")[:50]},
        "item_details": [{
            "id": "BILL",
            "price": int(gross_amount),
            "quantity": 1,
            "name": (item_title or "Tagihan sekolah")[:50],
        }],
        "credit_card": {"secure": True},
    }
    if finish_url:
        payload["callbacks"] = {"finish": finish_url}
    url = f"{_base(is_production)}/snap/v1/transactions"
    async with httpx.AsyncClient(timeout=20) as client:
        res = await client.post(url, headers=_headers(server_key), json=payload)
    if res.status_code >= 400:
        raise RuntimeError(f"Midtrans menolak transaksi (HTTP {res.status_code})")
    result: dict[str, Any] = res.json()
    return result


def verify_midtrans_signature(
    *, order_id: str, status_code: str, gross_amount: str, server_key: str, signature_key: str
) -> bool:
    raw = f"{order_id}{status_code}{gross_amount}{server_key}".encode()
    expected = hashlib.sha512(raw).hexdigest()
    return hmac.compare_digest(expected, (signature_key or "").lower())
