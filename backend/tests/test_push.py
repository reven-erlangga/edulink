"""Web Push end-to-end: VAPID + enkripsi aes128gcm + payload terdekripsi.

Menguji `app.services.push.send_push_many` terhadap endpoint HTTP lokal
(pengganti push service FCM/APNs) dan memastikan payload yang diterima dapat
didekripsi oleh kunci privat penerima (RFC 8291).
"""
from __future__ import annotations

import asyncio
import base64
import json
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer

import http_ece
import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec

from app.services.push import push_configured, send_push_many


def _b64u(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode()


class _Receiver(BaseHTTPRequestHandler):
    received: list[tuple[dict[str, str], bytes]] = []

    def do_POST(self):  # noqa: N802
        length = int(self.headers.get("content-length", 0))
        body = self.rfile.read(length)
        type(self).received.append(({k.lower(): v for k, v in self.headers.items()}, body))
        self.send_response(201)
        self.end_headers()

    def log_message(self, *args):  # noqa: D401
        return


@pytest.mark.asyncio
async def test_web_push_delivery_encrypted_payload():
    if not push_configured():
        pytest.skip("VAPID belum dikonfigurasi")
    _Receiver.received = []
    server = HTTPServer(("127.0.0.1", 0), _Receiver)
    port = server.server_address[1]
    threading.Thread(target=server.serve_forever, daemon=True).start()

    private_key = ec.generate_private_key(ec.SECP256R1())
    public_raw = private_key.public_key().public_bytes(
        serialization.Encoding.X962, serialization.PublicFormat.UncompressedPoint
    )
    auth_secret = b"0123456789abcdef"
    sub = {
        "endpoint": f"http://127.0.0.1:{port}/push/test",
        "p256dh": _b64u(public_raw),
        "auth": _b64u(auth_secret),
    }
    try:
        sent = await send_push_many(
            [sub], "Tugas baru: Guru piket Senin", "Anda ditugaskan sebagai guru piket.", "/tasks"
        )
    finally:
        server.shutdown()

    assert sent == 1
    assert len(_Receiver.received) == 1
    headers, body = _Receiver.received[0]
    assert headers["content-encoding"] == "aes128gcm"
    assert headers["authorization"].startswith("vapid t=")
    plain = http_ece.decrypt(body, private_key=private_key, auth_secret=auth_secret, version="aes128gcm")
    payload = json.loads(plain)
    assert payload == {
        "title": "Tugas baru: Guru piket Senin",
        "body": "Anda ditugaskan sebagai guru piket.",
        "url": "/tasks",
        "tag": "edulink",
    }
