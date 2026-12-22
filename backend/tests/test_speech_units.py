"""Unit speech helpers: roster prompt, probe/validate/decode WAV asli via stdlib wave."""
from __future__ import annotations

import io
import math
import struct
import wave

import pytest

from app.services.speech import (
    SpeechError,
    _roster_prompt,
    decode_to_float32_16k_mono,
    probe_audio_duration_seconds,
    validate_audio_bytes,
)


def _wav(seconds: float) -> bytes:
    buf = io.BytesIO()
    with wave.open(buf, "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(16000)
        frames = b"".join(
            struct.pack("<h", int(12000 * math.sin(2 * math.pi * 440 * i / 16000)))
            for i in range(int(16000 * seconds))
        )
        w.writeframes(frames)
    return buf.getvalue()


def test_roster_prompt_variants():
    assert _roster_prompt(None) is None
    assert _roster_prompt([]) is None
    assert _roster_prompt(["  ", ""]) is None
    p = _roster_prompt([" Budi ", "Siti"])
    assert p is not None and "Budi" in p and "Siti" in p


def test_probe_invalid_bytes_returns_none():
    assert probe_audio_duration_seconds(b"bukan audio") is None
    assert probe_audio_duration_seconds(b"") is None


def test_validate_invalid_bytes_raises_bad_audio():
    with pytest.raises(SpeechError) as ei:
        validate_audio_bytes(b"bukan audio sama sekali", 60)
    assert ei.value.code == "BAD_AUDIO"


def test_validate_and_probe_real_wav():
    data = _wav(1.0)
    dur = probe_audio_duration_seconds(data)
    assert dur is not None and 0.5 < dur < 1.6
    assert validate_audio_bytes(data, 60) is not None


def test_validate_too_long():
    with pytest.raises(SpeechError) as ei:
        validate_audio_bytes(_wav(3.0), 1)
    assert ei.value.code == "AUDIO_TOO_LONG"


def test_decode_real_wav():
    audio = decode_to_float32_16k_mono(_wav(0.5))
    assert audio.size > 4000


def test_decode_invalid_raises():
    with pytest.raises(Exception):  # noqa: B017 — av membuang error decode apa adanya
        decode_to_float32_16k_mono(b"bukan wav")


def test_roster_prompt_truncates_long_list():
    p = _roster_prompt([f"Siswa{i:04d}" for i in range(500)])
    assert p is not None and len(p) <= 1200


@pytest.mark.asyncio
async def test_transcribe_empty_raises():
    from app.services.speech import transcribe_audio

    with pytest.raises(SpeechError) as ei:
        await transcribe_audio(b"")
    assert ei.value.code == "BAD_AUDIO"


@pytest.mark.asyncio
async def test_transcribe_unknown_provider(monkeypatch):
    import types

    import app.services.speech as sp

    monkeypatch.setattr(sp, "settings", lambda: types.SimpleNamespace(stt_provider="unknownx", stt_timeout_seconds=5))
    with pytest.raises(SpeechError) as ei:
        await sp.transcribe_audio(b"audio-bytes")
    assert ei.value.code == "STT_UNAVAILABLE"


@pytest.mark.asyncio
async def test_transcribe_local_failure_wrapped(monkeypatch):
    import types

    import app.services.speech as sp

    monkeypatch.setattr(sp, "settings", lambda: types.SimpleNamespace(stt_provider="local", stt_timeout_seconds=5))

    def boom(*a):  # noqa: ANN001, ANN202
        raise RuntimeError("model hilang")

    monkeypatch.setattr(sp, "_transcribe_local", boom)
    monkeypatch.setattr(sp, "validate_audio_bytes", lambda b, m: 1.0)
    with pytest.raises(SpeechError) as ei:
        await sp.transcribe_audio(b"audio-bytes")
    assert ei.value.code == "STT_UNAVAILABLE"


def test_telemetry_disabled_by_default(monkeypatch):
    from app.core import telemetry

    monkeypatch.delenv("EDULINK_OTEL_ENABLED", raising=False)
    assert telemetry._enabled() is False
    telemetry.bootstrap()  # no-op saat mati, tidak boleh error
    monkeypatch.setenv("EDULINK_OTEL_ENABLED", "false")
    assert telemetry._enabled() is False
    monkeypatch.setenv("EDULINK_OTEL_ENABLED", "yes")
    assert telemetry._enabled() is True
