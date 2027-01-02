from __future__ import annotations

import base64
import json
import time

import pytest

from app.auth import parse_bearer, verify_token
from app.config import Config
from app.errors import ApiError
from app.features.uploads import domain as upload_domain
from app.integrations import RateLimiter
from app.storage import FSStorage, MemoryStorage, StorageError, parse_range
from tests.helpers import (
    ORG, OTHER_ORG, SCHOOL, SECRET, sign_token, sample_pdf, sample_png,
)


def test_verify_token_claims_and_permissions():
    token = sign_token(
        "55555555-5555-4555-8555-555555555553", ORG, ["teacher"], [SCHOOL],
        ["33333333-3333-4333-8333-333333333331"], tenant="demo",
    )
    user = verify_token(token, SECRET, issuer="edulink")
    assert user.user_id == "55555555-5555-4555-8555-555555555553"
    assert user.org_id == ORG
    assert user.roles == ["teacher"]
    assert user.schools == [SCHOOL]
    assert user.classes == ["33333333-3333-4333-8333-333333333331"]
    assert user.tenant == "demo"
    assert user.can_access_school(SCHOOL)
    assert not user.can_access_school("22222222-2222-4222-8222-222222222223")
    assert user.can_write_assessment()
    assert user.can_write_attendance()

    student = verify_token(sign_token("55555555-5555-4555-8555-555555555554", ORG, ["student"], [SCHOOL]), SECRET)
    assert student.can_access_school(SCHOOL)
    assert not student.can_write_assessment()
    assert not student.can_write_attendance()

    # Invalid cases.
    for bad in [
        "not-a-token",
        token + "x",
        sign_token("not-uuid", ORG),
        sign_token("55555555-5555-4555-8555-555555555553", ORG, exp_delta=-10),
        sign_token("55555555-5555-4555-8555-555555555553", ORG, secret="wrong"),
        sign_token("55555555-5555-4555-8555-555555555553", "not-org"),
        sign_token("55555555-5555-4555-8555-555555555553", ORG, issuer="other"),
    ]:
        with pytest.raises(ApiError) as ei:
            verify_token(bad, SECRET, issuer="edulink")
        assert ei.value.status == 401
    with pytest.raises(ApiError):
        verify_token(sign_token("55555555-5555-4555-8555-555555555553", ORG, aud="other"), SECRET, audience="x")
    assert parse_bearer("Bearer abc") == "abc"
    for bad_header in ["", "abc", "Basic abc", "Bearer", "Bearer a b"]:
        with pytest.raises(ApiError):
            parse_bearer(bad_header)


def test_config_yaml_env_and_validation(monkeypatch, tmp_path):
    cfg = Config.load("")
    assert cfg.port == 8110 and cfg.storage_driver == "memory"
    assert cfg.stt_provider == "local" and cfg.stt_max_audio_seconds == 30
    assert cfg.validate() is None

    monkeypatch.setenv("MEDIA_HTTP_PORT", "9001")
    monkeypatch.setenv("MEDIA_DB_STORE", "postgres")
    monkeypatch.setenv("MEDIA_DATABASE_URL", "postgresql://u:p@h/db")
    monkeypatch.setenv("MEDIA_STORAGE_DRIVER", "fs")
    monkeypatch.setenv("MEDIA_STORAGE_DIR", str(tmp_path))
    monkeypatch.setenv("MEDIA_STT_PROVIDER", "stub")
    monkeypatch.setenv("MEDIA_STT_STUB_TEXT", "hadir semua")
    monkeypatch.setenv("MEDIA_VOICE_ENABLED", "true")
    monkeypatch.setenv("MEDIA_VIDEO_HLS_SEGMENT_SECONDS", "4")
    loaded = Config.load("")
    assert loaded.port == 9001 and loaded.db_store == "postgres"
    assert loaded.storage_driver == "fs" and loaded.storage_dir == str(tmp_path)
    assert loaded.stt_provider == "stub" and loaded.stt_stub_text == "hadir semua"
    assert loaded.voice_enabled is True and loaded.video_hls_segment_seconds == 4

    for mut in [
        lambda c: setattr(c, "jwt_secret", " "),
        lambda c: setattr(c, "db_store", "nope"),
        lambda c: setattr(c, "db_store", "postgres") or setattr(c, "database_url", ""),
        lambda c: setattr(c, "port", 0),
        lambda c: setattr(c, "storage_driver", "fs") or setattr(c, "storage_dir", ""),
        lambda c: setattr(c, "stt_provider", "bad"),
        lambda c: setattr(c, "avatar_max_bytes", 0),
        lambda c: setattr(c, "voice_match_min_score", 2.0),
    ]:
        bad = Config()
        mut(bad)
        with pytest.raises(ValueError):
            bad.validate()

    # YAML config parsing with nested sections.
    for key in [
        "MEDIA_HTTP_PORT", "MEDIA_DB_STORE", "MEDIA_DATABASE_URL", "MEDIA_STORAGE_DRIVER",
        "MEDIA_STORAGE_DIR", "MEDIA_STT_PROVIDER", "MEDIA_STT_STUB_TEXT",
        "MEDIA_VOICE_ENABLED", "MEDIA_VIDEO_HLS_SEGMENT_SECONDS",
    ]:
        monkeypatch.delenv(key, raising=False)
    yaml_path = tmp_path / "media.yaml"
    yaml_path.write_text(
        "server:\n  port: 8111\nstorage:\n  driver: fs\n  dir: " + str(tmp_path) + "\n"
        "video:\n  hls_segment_seconds: 5\n  rendition_heights: '360,720'\n"
        "voice:\n  enabled: true\n  status_lexicon:\n    hadir: ['siap']\n"
        "stt:\n  provider: stub\n  stub_text: halo\n",
        encoding="utf-8",
    )
    parsed = Config.load(str(yaml_path))
    assert parsed.port == 8111 and parsed.video_hls_segment_seconds == 5
    assert parsed.video_rendition_heights == "360,720"
    assert parsed.voice_enabled is True and parsed.voice_status_lexicon == {"hadir": ["siap"]}
    assert parsed.stt_provider == "stub" and parsed.stt_stub_text == "halo"


def test_storage_memory_fs_and_range(tmp_path):
    for storage in [MemoryStorage(), FSStorage(str(tmp_path / "store"))]:
        assert storage.health() is True
        payload = b"halo-dunia-" + b"x" * 100
        storage.put_bytes("avatars/a.txt", payload, "text/plain")
        assert storage.exists("avatars/a.txt")
        meta = storage.head("avatars/a.txt")
        assert meta and meta["size"] == len(payload) and meta["mime"] == "text/plain"
        assert storage.get_bytes("avatars/a.txt") == payload
        obj = storage.get_object("avatars/a.txt", "bytes=0-9")
        assert obj["content_range"].startswith("bytes 0-9/")
        assert obj["body"].read() == payload[:10]
        assert storage.list_keys("avatars/") == ["avatars/a.txt"]
        assert storage.delete_prefix("avatars/") == 1
        assert not storage.exists("avatars/a.txt")
        with pytest.raises(FileNotFoundError):
            storage.get_object("avatars/missing")
        storage.put_file("chat/f.bin", tmp_path / "src.bin" if False else _tmp_file(tmp_path, b"abc"), "application/octet-stream")
        assert storage.get_bytes("chat/f.bin") == b"abc"

    assert parse_range(None, 100) is None
    assert parse_range("bytes=0-9", 100) == (0, 9)
    assert parse_range("bytes=90-", 100) == (90, 99)
    assert parse_range("bytes=-10", 100) == (90, 99)
    assert parse_range("bytes=0-999", 100) == (0, 99)
    for bad in ["bytes=100-200", "bytes=5-2", "bytes=abc", "items=0-1"]:
        with pytest.raises(ValueError):
            parse_range(bad, 100)


def _tmp_file(tmp_path, data: bytes):
    p = tmp_path / "tmp.bin"
    p.write_bytes(data)
    return p


def test_upload_domain_validators_and_rate_limiter():
    assert upload_domain.sanitize_name(" a/b?.png ", "x") == "a_b_.png"
    assert upload_domain.sanitize_name("", "default") == "default"
    assert upload_domain.detect_image_bytes(sample_png()) == ("png", "image/png")
    ext, mime, raw = upload_domain.decode_image_data_url(
        "data:image/png;base64," + base64.b64encode(sample_png()).decode(), 10000,
    )
    assert ext == "png" and mime == "image/png" and raw.startswith(b"\x89PNG")
    with pytest.raises(ApiError):
        upload_domain.decode_image_data_url("data:text/plain;base64,AAAA", 10000)
    with pytest.raises(ApiError):
        upload_domain.decode_image_data_url("data:image/png;base64,!!!", 10000)
    with pytest.raises(ApiError):
        upload_domain.decode_image_data_url("data:image/png;base64," + base64.b64encode(b"notpng").decode(), 10000)
    with pytest.raises(ApiError):
        upload_domain.decode_image_data_url("data:image/png;base64," + base64.b64encode(sample_png()).decode(), 5)

    mime, raw = upload_domain.decode_any_data_url("data:application/pdf;base64," + base64.b64encode(sample_pdf()).decode())
    assert mime == "application/pdf" and upload_domain.validate_chat_file(mime, raw) == "pdf"
    assert upload_domain.validate_chat_file("text/plain", b"catatan") == "txt"
    assert upload_domain.validate_chat_file("application/zip", b"PK\x03\x04rest") == "zip"
    assert upload_domain.validate_chat_file("application/vnd.openxmlformats-officedocument.wordprocessingml.document", b"PK\x03\x04x") == "docx"
    assert upload_domain.validate_chat_file("image/png", b"notpng") is None

    canonical_ext, canonical_mime, _ = upload_domain.validate_material(sample_pdf(), "modul.pdf", None)
    assert canonical_ext == "pdf" and canonical_mime == "application/pdf"
    assert upload_domain.validate_material(sample_png(), "foto.png", "")[0] == "png"
    with pytest.raises(ApiError):
        upload_domain.validate_material(b"hello", "x.exe", "application/octet-stream")
    with pytest.raises(ApiError):
        upload_domain.validate_material(b"not pdf", "x.pdf", "application/pdf")
    with pytest.raises(ApiError):
        upload_domain.validate_material(b"abc\x00def", "x.txt", "text/plain")
    assert upload_domain.is_public_key("avatars/a.png")
    assert not upload_domain.is_public_key("../secret")
    assert not upload_domain.is_public_key("secrets/a.txt")

    limiter = RateLimiter()
    assert limiter.allow("k", 2) and limiter.allow("k", 2)
    assert not limiter.allow("k", 2)
    limiter.reset()
    assert limiter.allow("k", 2)
