"""Security baseline tests (plans/33 §7) — config dan logging."""
from __future__ import annotations

import pytest

from app.core.config import Settings
from app.shared.logging import mask_pii_processor


def _prod_kwargs(**overrides):
    base = {
        "_env_file": None,
        "env": "production",
        "jwt_secret": "prod-jwt-secret-yang-kuat-123456",
        "vapid_private_key": "prod-vapid-private-key",
        "integration_kek": "cHJvZC1rZWstMy1ieXRlcy1rZWstMy1ieXRlcw==",
        "s3_secret_key": "prod-s3-secret",
        "database_url_tenant": "postgresql+psycopg://edulink_api:secret-kuat@db.internal/edulink_tenant",
        "database_url_platform": "postgresql+psycopg://edulink_portal:secret-kuat@db.internal/edulink_platform",
        "migration_url_tenant": "postgresql+psycopg://postgres:secret-kuat@db.internal/edulink_tenant",
        "migration_url_platform": "postgresql+psycopg://postgres:secret-kuat@db.internal/edulink_platform",
    }
    base.update(overrides)
    return base


def test_production_rejects_default_secrets():
    with pytest.raises(Exception) as exc:
        Settings(**_prod_kwargs(jwt_secret="dev-only-change-me"))
    assert "EDULINK_JWT_SECRET" in str(exc.value)


def test_production_accepts_rotated_secrets():
    cfg = Settings(**_prod_kwargs())
    assert cfg.env == "production"
    assert cfg.http_max_body_mb >= 1


def test_dev_defaults_still_allowed():
    cfg = Settings(_env_file=None, env="dev")
    assert cfg.env == "dev"


def test_logging_masking_removes_sensitive_values():
    out = mask_pii_processor(
        None,  # type: ignore[arg-type]
        "error",
        {
            "event": "auth.failed",
            "email": "siswa@contoh.id",
            "token": "rahasia-token",
            "nested": {"phone": "081234567890", "note": "hubungi 081234567890"},
        },
    )
    rendered = str(out)
    assert "siswa@contoh.id" not in rendered
    assert "rahasia-token" not in rendered
    assert "081234567890" not in rendered
    assert out["event"] == "auth.failed"
