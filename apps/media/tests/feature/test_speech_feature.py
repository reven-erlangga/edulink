from __future__ import annotations

import io

from app.features.speech.stt import SpeechError, TranscriptResult
from tests.helpers import (
    CLASS, CLASS2, ORG, SCHOOL, STU1, STU2, SESSION,
    auth, sample_wav, token_owner, token_student, token_teacher, token_teacher_other_school,
)


def _voice(client, token: str | None, *, class_id: str = CLASS, date_s: str = "2026-12-20",
           session_id: str | None = None, audio: bytes | None = None,
           filename: str = "voice.wav", content_type: str = "audio/wav"):
    headers = auth(token) if token else {}
    data = {"classId": class_id, "date": date_s}
    if session_id:
        data["sessionId"] = session_id
    data["audio"] = (io.BytesIO(sample_wav(1.0) if audio is None else audio), filename, content_type)
    return client.post("/attendance/voice", headers=headers, data=data, content_type="multipart/form-data")


def test_generic_speech_transcribe_success_and_errors(env):
    client = env["client"]
    wav = sample_wav(1.0)
    assert client.post("/api/v1/media/speech/transcribe",
                       data={"audio": (io.BytesIO(wav), "a.wav", "audio/wav")},
                       content_type="multipart/form-data").status_code == 401
    token = token_teacher()
    res = client.post(
        "/api/v1/media/speech/transcribe", headers=auth(token),
        data={
            "audio": (io.BytesIO(wav), "a.wav", "audio/wav"),
            "language": "id-ID",
            "roster_hint": '["Budi Sutanto", "Siti Aminah"]',
        },
        content_type="multipart/form-data",
    )
    assert res.status_code == 200, res.get_json()
    body = res.get_json()
    assert body["text"] == "Budi sakit, Siti izin, sisanya hadir"
    assert body["provider"] == "stub" and body["language"] == "id-ID"
    assert 500 <= body["duration_ms"] <= 1500

    # Mutate stub text + content type validation + empty audio.
    old_text = env["cfg"].stt_stub_text
    env["cfg"].stt_stub_text = "semua hadir"
    res = client.post(
        "/api/v1/media/speech/transcribe", headers=auth(token),
        data={"audio": (io.BytesIO(b"dummy"), "a.webm", "audio/webm")},
        content_type="multipart/form-data",
    )
    assert res.status_code == 200 and res.get_json()["text"] == "semua hadir"
    env["cfg"].stt_stub_text = old_text

    bad_type = client.post(
        "/api/v1/media/speech/transcribe", headers=auth(token),
        data={"audio": (io.BytesIO(wav), "a.txt", "text/plain")},
        content_type="multipart/form-data",
    )
    assert bad_type.status_code == 400
    empty = client.post(
        "/api/v1/media/speech/transcribe", headers=auth(token),
        data={"audio": (io.BytesIO(b""), "a.wav", "audio/wav")},
        content_type="multipart/form-data",
    )
    assert empty.status_code == 400
    missing = client.post("/api/v1/media/speech/transcribe", headers=auth(token),
                          data={}, content_type="multipart/form-data")
    assert missing.status_code == 400

    # Error mapping from STT errors.
    original = env["stt"].transcribe

    def raise_code(code: str):
        def _f(*args, **kwargs):
            raise SpeechError(code, f"test {code}")
        return _f

    for code, want in [
        ("BAD_AUDIO", 400), ("AUDIO_TOO_LONG", 422),
        ("STT_UNAVAILABLE", 503), ("STT_TIMEOUT", 504),
    ]:
        env["stt"].transcribe = raise_code(code)
        try:
            res = client.post(
                "/api/v1/media/speech/transcribe", headers=auth(token),
                data={"audio": (io.BytesIO(wav), "a.wav", "audio/wav")},
                content_type="multipart/form-data",
            )
            assert res.status_code == want, (code, res.get_json())
        finally:
            env["stt"].transcribe = original


def test_attendance_voice_permissions_config_consent_rate_limit_and_parse(env):
    client = env["client"]
    teacher = token_teacher()
    wav = sample_wav(1.0)

    assert _voice(client, None).status_code == 401
    assert _voice(client, token_student()).status_code == 403
    other_school = _voice(client, token_teacher_other_school())
    assert other_school.status_code == 403
    assert _voice(client, teacher, class_id="not-uuid").status_code == 400
    assert _voice(client, teacher, date_s="20-12-2026").status_code == 400
    assert _voice(client, teacher, class_id="33333333-3333-4333-8333-333333333399").status_code == 404
    assert _voice(client, teacher, audio=b"").status_code == 400
    assert _voice(client, teacher, filename="x.txt", content_type="text/plain").status_code == 400

    # Session validation.
    assert _voice(client, teacher, session_id="77777777-7777-4777-8777-777777777779").status_code == 404
    other_session = "77777777-7777-4777-8777-777777777772"
    env["academic"].sessions[other_session] = {"id": other_session, "class_id": CLASS2}
    assert _voice(client, teacher, session_id=other_session).status_code == 404
    # Class from another school is out of token scope.
    assert _voice(client, teacher, class_id=CLASS2).status_code == 403

    # Disabled.
    env["platform"].configs[SCHOOL]["attendance.voice_enabled"] = False
    res = _voice(client, teacher)
    assert res.status_code == 403 and "belum diaktifkan" in res.get_json()["error"]["message"]
    env["platform"].configs[SCHOOL]["attendance.voice_enabled"] = True

    # Consent required but not recorded.
    env["platform"].configs[SCHOOL]["attendance.voice_require_consent"] = True
    res = _voice(client, teacher)
    assert res.status_code == 403 and "Persetujuan" in res.get_json()["error"]["message"]
    env["platform"].consents[SCHOOL] = True
    env["limiter"].reset()

    # Oversize using platform config 1 MB.
    env["platform"].configs[SCHOOL]["attendance.voice_max_audio_mb"] = 1
    big = _voice(client, teacher, audio=b"a" * (1024 * 1024 + 5))
    assert big.status_code == 413
    env["platform"].configs[SCHOOL]["attendance.voice_max_audio_mb"] = 5
    env["limiter"].reset()

    # Success with stub transcript and roster parser (including session).
    res = _voice(client, teacher, session_id=SESSION)
    assert res.status_code == 200, res.get_json()
    body = res.get_json()
    assert body["transcript"].startswith("Budi sakit")
    assert body["language"] == "id-ID" and body["provider"] == "stub"
    assert 500 <= body["durationMs"] <= 1500
    props = {p["studentName"]: p for p in body["proposals"]}
    assert props["Budi Sutanto"]["status"] == "sakit"
    assert props["Siti Aminah"]["status"] == "izin"
    assert body["ambiguous"] == [] and body["conflicts"] == []

    # Rate limit.
    env["platform"].configs[SCHOOL]["attendance.voice_rate_per_minute"] = 1
    env["limiter"].reset()
    first = _voice(client, teacher)
    assert first.status_code == 200
    second = _voice(client, teacher)
    assert second.status_code == 429 and second.get_json()["error"]["code"] == "RATE_LIMITED"
    env["limiter"].reset()
    env["platform"].configs[SCHOOL]["attendance.voice_rate_per_minute"] = 10

    # STT error mapping through voice endpoint.
    original = env["stt"].transcribe

    def raise_code(code: str):
        def _f(*args, **kwargs):
            raise SpeechError(code, f"test {code}")
        return _f

    for code, want in [("AUDIO_TOO_LONG", 422), ("STT_UNAVAILABLE", 503), ("STT_TIMEOUT", 504)]:
        env["stt"].transcribe = raise_code(code)
        env["limiter"].reset()
        try:
            res = _voice(client, teacher)
            assert res.status_code == want, (code, res.get_json())
        finally:
            env["stt"].transcribe = original
