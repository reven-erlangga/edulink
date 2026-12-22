"""Unit rate_limit (memori) + mailer templates/config."""
from __future__ import annotations

from app.services import mailer, rate_limit


def test_rate_limit_memory_window():
    rate_limit.reset()
    assert rate_limit.allow("k1", 2, 60) is True
    assert rate_limit.allow("k1", 2, 60) is True
    assert rate_limit.allow("k1", 2, 60) is False
    assert rate_limit.allow("k2", 1, 60) is True
    rate_limit.reset()
    assert rate_limit.allow("k1", 1, 60) is True


def test_mailer_config_and_templates():
    cfg = mailer.mail_config()
    assert isinstance(cfg, dict)
    assert mailer._none_if_null("  x ") == "x"
    assert mailer._none_if_null("  ") is None
    assert mailer._none_if_null(None) is None
    subj, body = mailer.invitation_mail("Budi", "Yayasan Demo", "teacher", "tok123", "http://localhost:4321")
    assert "Budi" in body and "tok123" in body
    subj2, body2 = mailer.reset_mail("Budi", "Yayasan Demo", "tok456", "http://localhost:4321")
    assert "tok456" in body2
    subj3, body3 = mailer.welcome_mail("Budi", "Yayasan Demo", "http://localhost:4321")
    assert "Budi" in body3 and "Yayasan Demo" in body3
