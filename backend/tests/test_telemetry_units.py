"""Unit telemetry bootstrap (OTel) — aktif hanya bila env meminta; provider stub lokal."""
from __future__ import annotations


def test_bootstrap_enabled_installs_once(monkeypatch):
    from app.core import telemetry

    monkeypatch.setenv("EDULINK_OTEL_ENABLED", "true")
    monkeypatch.setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")
    monkeypatch.setattr(telemetry, "_bootstrapped", False)
    telemetry.bootstrap()
    assert telemetry._bootstrapped is True
    telemetry.bootstrap()  # idempotent — panggilan kedua no-op


def test_instrument_app_noop_when_disabled(monkeypatch):
    from app.core import telemetry

    monkeypatch.delenv("EDULINK_OTEL_ENABLED", raising=False)
    telemetry.instrument_app(object())  # tidak boleh error / memasang apa pun
