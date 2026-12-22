"""Unit validasi lampiran chat (jalur lokal) + _is_org_admin."""
from __future__ import annotations

import types

import pytest
from graphql import GraphQLError

from app.features.communications.api.helpers import _is_org_admin, _validate_chat_attachment


def _att(url, name="foto.png", mime="image/png", size=100):
    return types.SimpleNamespace(url=url, name=name, mime=mime, size=size)


def test_none_attachment():
    assert _validate_chat_attachment(None) is None


def test_invalid_url_rejected():
    with pytest.raises(GraphQLError):
        _validate_chat_attachment(_att("https://jahat.example/x.png"))


def test_missing_object_rejected(monkeypatch):
    import app.features.communications.api.helpers as h

    monkeypatch.setattr(h, "get_storage", lambda: types.SimpleNamespace(exists=lambda k: False))
    with pytest.raises(GraphQLError):
        _validate_chat_attachment(_att("http://localhost:8100/media/object/chat/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.png"))


def test_object_attachment_accepted(monkeypatch):
    import app.features.communications.api.helpers as h

    monkeypatch.setattr(h, "get_storage", lambda: types.SimpleNamespace(exists=lambda k: True))
    out = _validate_chat_attachment(_att("http://localhost:8100/media/object/chat/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.png", size=99999999))
    assert out is not None and out["size"] <= 5 * 1024 * 1024


def test_is_org_admin_roles():
    assert _is_org_admin(types.SimpleNamespace(roles={"owner"})) is True
    assert _is_org_admin(types.SimpleNamespace(roles={"admin"})) is True
    assert _is_org_admin(types.SimpleNamespace(roles={"teacher"})) is False
