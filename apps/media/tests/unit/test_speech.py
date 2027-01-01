from __future__ import annotations

import concurrent.futures
import time

import pytest

from app.config import Config
from app.features.speech import stt as stt_mod
from app.features.speech.stt import (
    SpeechError, SttEngine, decode_to_float32_16k_mono, probe_audio_duration_seconds,
    roster_prompt, validate_audio_bytes,
)
from app.features.speech.voice_parser import parse_attendance_transcript
from tests.helpers import sample_wav

ROSTER = [
    {"id": "s1", "full_name": "Budi Sutanto", "preferred_name": None},
    {"id": "s2", "full_name": "Siti Aminah", "preferred_name": None},
    {"id": "s3", "full_name": "Andi Pratama", "preferred_name": None},
    {"id": "s4", "full_name": "Dedi Kurniawan", "preferred_name": None},
    {"id": "s5", "full_name": "Muhammad Rizky", "preferred_name": "Rizky"},
]


def _by_id(result):
    return {p["studentId"]: p for p in result["proposals"]}


def test_stt_helpers_and_provider_behavior(monkeypatch):
    assert roster_prompt(None) is None and roster_prompt([]) is None and roster_prompt([" ", ""]) is None
    prompt = roster_prompt([" Budi ", "Siti"])
    assert prompt and "Budi" in prompt and "Siti" in prompt
    long_prompt = roster_prompt([f"Siswa{i:04d}" for i in range(500)])
    assert long_prompt and len(long_prompt) <= 1200

    assert probe_audio_duration_seconds(b"bukan audio") is None
    assert probe_audio_duration_seconds(b"") is None
    with pytest.raises(SpeechError) as ei:
        validate_audio_bytes(b"bukan audio sama sekali", 60)
    assert ei.value.code == "BAD_AUDIO"
    wav = sample_wav(1.0)
    dur = probe_audio_duration_seconds(wav)
    assert dur is not None and 0.5 < dur < 1.6
    assert validate_audio_bytes(wav, 60) is not None
    with pytest.raises(SpeechError) as ei:
        validate_audio_bytes(sample_wav(3.0), 1)
    assert ei.value.code == "AUDIO_TOO_LONG"

    # decode requires optional PyAV; without it raises a clean error.
    try:
        import av  # noqa: F401
        audio = decode_to_float32_16k_mono(sample_wav(0.2))
        assert audio.size > 1000
    except ImportError:
        pass
    with pytest.raises(Exception):
        decode_to_float32_16k_mono(b"bukan wav")

    cfg = Config(jwt_secret="x", stt_provider="stub", stt_stub_text="semua hadir")
    engine = SttEngine(cfg)
    res = engine.transcribe(sample_wav(1.0), "audio/wav")
    assert res.text == "semua hadir" and res.provider == "stub" and res.language == "id-ID"
    assert 500 <= res.duration_ms <= 1500
    with pytest.raises(SpeechError) as ei:
        engine.transcribe(b"")
    assert ei.value.code == "BAD_AUDIO"

    bad_cfg = Config(jwt_secret="x", stt_provider="unknown")
    with pytest.raises(SpeechError) as ei:
        SttEngine(bad_cfg).transcribe(b"audio")
    assert ei.value.code == "STT_UNAVAILABLE"

    local_cfg = Config(jwt_secret="x", stt_provider="local", stt_timeout_seconds=5)
    local = SttEngine(local_cfg)
    with pytest.raises(SpeechError) as ei:
        local.transcribe(b"bukan audio")
    assert ei.value.code == "BAD_AUDIO"
    monkeypatch.setattr(stt_mod, "validate_audio_bytes", lambda b, m: 1.0)
    monkeypatch.setattr(stt_mod, "_transcribe_local", lambda *a: (_ for _ in ()).throw(RuntimeError("model hilang")))
    with pytest.raises(SpeechError) as ei:
        local.transcribe(b"audio")
    assert ei.value.code == "STT_UNAVAILABLE"


def test_voice_parser_exceptions_collective_and_shared_names():
    out = parse_attendance_transcript("Budi sakit, Siti izin, Andi alpa, sisanya hadir", ROSTER)
    m = _by_id(out)
    assert m["s1"]["status"] == "sakit" and m["s2"]["status"] == "izin"
    assert m["s3"]["status"] == "alpa" and m["s4"]["status"] == "hadir" and m["s5"]["status"] == "hadir"
    assert out["unrecognized"] == [] and out["ambiguous"] == [] and out["conflicts"] == []

    all_hadir = _by_id(parse_attendance_transcript("semua hadir", ROSTER))
    assert set(all_hadir) == {"s1", "s2", "s3", "s4", "s5"}
    assert all(p["status"] == "hadir" for p in all_hadir.values())

    except_siti = _by_id(parse_attendance_transcript("semua hadir kecuali Siti", ROSTER))
    assert "s2" not in except_siti and set(except_siti) == {"s1", "s3", "s4", "s5"}
    mixed = _by_id(parse_attendance_transcript("Budi sakit, semua hadir", ROSTER))
    assert mixed["s1"]["status"] == "sakit" and mixed["s2"]["status"] == "hadir"

    out = _by_id(parse_attendance_transcript("Budi dan Andi sakit", ROSTER))
    assert out["s1"]["status"] == "sakit" and out["s3"]["status"] == "sakit"
    out2 = _by_id(parse_attendance_transcript("Budi, Andi, Siti sakit", ROSTER))
    assert {k for k, v in out2.items() if v["status"] == "sakit"} == {"s1", "s2", "s3"}
    out3 = _by_id(parse_attendance_transcript("Budi sakit dan Siti izin", ROSTER))
    assert out3["s1"]["status"] == "sakit" and out3["s2"]["status"] == "izin"


def test_voice_parser_fuzzy_ambiguous_conflicts_and_edge_cases():
    out = _by_id(parse_attendance_transcript("Budi Su Tanto sakit demam", ROSTER))
    assert out["s1"]["studentName"] == "Budi Sutanto"
    assert out["s1"]["status"] == "sakit" and out["s1"]["note"] == "demam"
    assert out["s1"]["confidence"] >= 0.72
    out2 = _by_id(parse_attendance_transcript("rizky izin acara keluarga", ROSTER))
    assert out2["s5"]["status"] == "izin" and out2["s5"]["note"] == "acara keluarga"
    out3 = _by_id(parse_attendance_transcript("sity aminah hadir", ROSTER))
    assert out3["s2"]["status"] == "hadir"

    roster = [
        {"id": "a", "full_name": "Budi Santoso", "preferred_name": None},
        {"id": "b", "full_name": "Budi Sutanto", "preferred_name": None},
        {"id": "c", "full_name": "Siti Aminah", "preferred_name": None},
    ]
    amb = parse_attendance_transcript("Budi sakit", roster)
    assert amb["proposals"] == [] and len(amb["ambiguous"]) == 1
    assert amb["ambiguous"][0]["mention"] == "budi"
    assert {c["studentId"] for c in amb["ambiguous"][0]["candidates"]} == {"a", "b"}

    conflict = parse_attendance_transcript("Budi hadir, Budi alpa", ROSTER)
    assert conflict["proposals"] == [] and len(conflict["conflicts"]) == 1
    assert {o["status"] for o in conflict["conflicts"][0]["options"]} == {"hadir", "alpa"}
    dup = parse_attendance_transcript("Budi hadir, Budi hadir", ROSTER)
    assert len(dup["proposals"]) == 1 and dup["conflicts"] == []
    unknown = parse_attendance_transcript("Xyz sakit", ROSTER)
    assert unknown["proposals"] == [] and "xyz" in unknown["unrecognized"]
    phrases = _by_id(parse_attendance_transcript("Budi tidak hadir, Siti masuk angin", ROSTER))
    assert phrases["s1"]["status"] == "alpa" and phrases["s2"]["status"] == "sakit"
    custom = parse_attendance_transcript("Budi siap", ROSTER, lexicon={"hadir": ["siap"], "sakit": ["demam"]})
    assert _by_id(custom)["s1"]["status"] == "hadir"

    pending = parse_attendance_transcript("Budi", ROSTER)
    assert pending["proposals"] == [] and any("budi" in x for x in pending["ignored"])
    empty = parse_attendance_transcript("", ROSTER)
    assert empty["proposals"] == [] and empty["transcript"] == ""
    exc = parse_attendance_transcript("semua hadir kecuali Budi dan Siti", ROSTER)
    assert exc["proposals"] and all(p["studentId"] != "s1" and p["studentId"] != "s2" for p in exc["proposals"])
