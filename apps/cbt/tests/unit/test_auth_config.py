from __future__ import annotations

import pytest

from app.auth import AuthUser, parse_bearer, verify_token
from app.config import Config
from app.errors import ApiError
from tests.helpers import ORG, SCHOOL, TEACHER_ID, sign_token


def test_verify_token_extracts_roles_and_scopes():
    token = sign_token(TEACHER_ID, roles=["teacher"], schools=[SCHOOL], classes=[])
    user = verify_token(token, "test-cbt-secret", issuer="edulink")
    assert isinstance(user, AuthUser)
    assert user.user_id == TEACHER_ID and user.org_id == ORG
    assert user.has_role("teacher") and user.can_write_assessment()
    assert not user.has_org_role()
    assert user.can_access_school(SCHOOL)
    assert user.can_access_school(None)
    assert not user.can_access_school("22222222-2222-4222-8222-222222222223")
    assert parse_bearer(f"Bearer {token}") == token


def test_rejects_bad_tokens():
    cases = [
        "not-a-token",
        sign_token(TEACHER_ID, secret="wrong"),
        sign_token(TEACHER_ID, exp_delta=-3600),
        sign_token(TEACHER_ID, issuer="other"),
    ]
    for token in cases:
        with pytest.raises(ApiError):
            verify_token(token, "test-cbt-secret", issuer="edulink")
    with pytest.raises(ApiError):
        parse_bearer("")
    with pytest.raises(ApiError):
        parse_bearer("Basic abc")


def test_config_defaults_and_env(tmp_path, monkeypatch):
    cfg = Config()
    cfg.validate()
    assert cfg.port == 8109 and cfg.max_violations == 3
    assert "tab_hidden" in cfg.exam_defaults()["counted_events"]

    bad = Config(db_store="postgres", database_url="")
    with pytest.raises(ValueError):
        bad.validate()
    with pytest.raises(ValueError):
        Config(jwt_secret=" ").validate()

    path = tmp_path / "config.yaml"
    path.write_text("""
server:
  port: 9999
database:
  store: memory
auth:
  jwt_secret: from-yaml
exam:
  max_violations: 5
  submit_grace_seconds: 10
""")
    monkeypatch.setenv("CBT_JWT_SECRET", "from-env")
    monkeypatch.setenv("CBT_EXAM_MAX_VIOLATIONS", "7")
    loaded = Config.load(str(path))
    assert loaded.port == 9999
    assert loaded.jwt_secret == "from-env"
    assert loaded.max_violations == 7
    assert loaded.submit_grace_seconds == 10
