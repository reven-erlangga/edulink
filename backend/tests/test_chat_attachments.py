"""Validasi lampiran chat (pure unit): URL upload asli, tolak URL asing/file hilang."""
from __future__ import annotations

import uuid
from pathlib import Path

import pytest
import strawberry

from app.api.graphql.tenant_extensions import ChatAttachmentInput, _validate_chat_attachment

UPLOAD_DIR = Path(__file__).resolve().parents[1] / "uploads" / "chat"


def test_validate_attachment_accepts_real_upload_and_rejects_foreign_url():
    UPLOAD_DIR.mkdir(parents=True, exist_ok=True)
    stored = f"{uuid.uuid4().hex}.png"
    target = UPLOAD_DIR / stored
    target.write_bytes(b"\x89PNG\r\n\x1a\nfake")
    try:
        att = ChatAttachmentInput(
            url=f"http://127.0.0.1:8101/uploads/chat/{stored}",
            name="foto.png", mime="image/png", size=13,
        )
        out = _validate_chat_attachment(att)
        assert out and out["name"] == "foto.png" and out["size"] == 13 and out["url"].endswith(stored)

        for bad_url in [
            "https://evil.example/uploads/chat/" + "a" * 32 + ".png",
            "javascript:alert(1)",
            "/uploads/chat/" + "b" * 32 + ".png",
            f"http://127.0.0.1:8101/uploads/chat/{uuid.uuid4().hex}.png",
        ]:
            with pytest.raises(strawberry.exceptions.GraphQLError) as exc:
                _validate_chat_attachment(ChatAttachmentInput(url=bad_url, name="x", mime="image/png", size=1))
            assert exc.value.extensions["code"] == "BAD_REQUEST"

        clamped = _validate_chat_attachment(
            ChatAttachmentInput(url=att.url, name="n" * 300, mime="IMAGE/PNG", size=99_999_999)
        )
        assert clamped and len(clamped["name"]) <= 180 and clamped["size"] <= 5 * 1024 * 1024
        assert clamped["mime"] == "image/png"
        assert _validate_chat_attachment(None) is None
    finally:
        target.unlink(missing_ok=True)
