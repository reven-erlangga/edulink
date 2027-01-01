"""Speech transcription and attendance voice parsing service."""
from __future__ import annotations

import uuid
from datetime import date
from typing import Any

from app.auth import AuthUser
from app.config import Config
from app.errors import ApiError, bad_request, forbidden, not_found, payload_too_large, service_unavailable
from app.features.speech.stt import ALLOWED_AUDIO_MIME, SpeechError
from app.features.speech.voice_parser import parse_attendance_transcript


def _speech_error(exc: SpeechError) -> ApiError:
    status = {
        "BAD_AUDIO": 400, "AUDIO_TOO_LONG": 422,
        "STT_TIMEOUT": 504, "STT_UNAVAILABLE": 503,
    }.get(exc.code, 500)
    code = exc.code if exc.code in {"AUDIO_TOO_LONG", "STT_TIMEOUT", "STT_UNAVAILABLE"} else "BAD_REQUEST"
    return ApiError(status, code, exc.message)


def _as_bool(value: Any, fallback: bool) -> bool:
    if isinstance(value, bool):
        return value
    if isinstance(value, str):
        s = value.strip().lower()
        if s in {"1", "true", "yes", "on"}:
            return True
        if s in {"0", "false", "no", "off"}:
            return False
    if isinstance(value, (int, float)):
        return bool(value)
    return fallback


def _as_int(value: Any, fallback: int) -> int:
    try:
        return int(value)
    except Exception:  # noqa: BLE001
        return fallback


def _as_float(value: Any, fallback: float) -> float:
    try:
        return float(value)
    except Exception:  # noqa: BLE001
        return fallback


class SpeechService:
    def __init__(self, engine: Any, cfg: Config, academic: Any | None = None,
                 platform: Any | None = None, limiter: Any | None = None) -> None:
        self.engine = engine
        self.cfg = cfg
        self.academic = academic
        self.platform = platform
        self.limiter = limiter

    def transcribe(self, auth: AuthUser, audio_bytes: bytes, content_type: str | None = None,
                   language: str = "id-ID", roster_hint: list[str] | None = None,
                   max_seconds: int | None = None) -> dict[str, Any]:
        if not audio_bytes:
            raise ApiError(400, "BAD_REQUEST", "Audio kosong")
        if content_type:
            ctype = content_type.split(";")[0].strip().lower()
            if ctype and ctype not in ALLOWED_AUDIO_MIME and not ctype.startswith("audio/"):
                raise bad_request("Tipe audio tidak didukung")
        limit = max(5, int(max_seconds if max_seconds is not None else self.cfg.stt_max_audio_seconds))
        try:
            res = self.engine.transcribe(
                audio_bytes, content_type, language=language or "id-ID",
                roster_hint=roster_hint, max_seconds=limit,
            )
        except SpeechError as exc:
            raise _speech_error(exc) from exc
        return {
            "text": res.text, "language": res.language,
            "duration_ms": res.duration_ms, "provider": res.provider,
        }

    def _voice_config(self, auth: AuthUser, school_id: str) -> dict[str, Any]:
        values = self.platform.get_config(auth.raw_token, school_id) if self.platform is not None else {}
        cfg = self.cfg
        return {
            "enabled": _as_bool(values.get("attendance.voice_enabled"), cfg.voice_enabled),
            "max_audio_mb": _as_int(values.get("attendance.voice_max_audio_mb"), cfg.voice_max_audio_mb),
            "max_audio_seconds": _as_int(values.get("attendance.voice_max_audio_seconds"), cfg.voice_max_audio_seconds),
            "rate_per_minute": _as_int(values.get("attendance.voice_rate_per_minute"), cfg.voice_rate_per_minute),
            "require_consent": _as_bool(values.get("attendance.voice_require_consent"), cfg.voice_require_consent),
            "match_min_score": _as_float(values.get("attendance.voice_match_min_score"), cfg.voice_match_min_score),
            "ambiguous_margin": _as_float(values.get("attendance.voice_ambiguous_margin"), cfg.voice_ambiguous_margin),
            "lexicon": values.get("attendance.voice_status_lexicon") if isinstance(values.get("attendance.voice_status_lexicon"), dict) else cfg.voice_status_lexicon,
        }

    def attendance_voice(self, auth: AuthUser, class_id: str, date_s: str, session_id: str | None,
                         audio_bytes: bytes, content_type: str | None = None,
                         filename: str = "voice.webm") -> dict[str, Any]:
        if not auth.can_write_attendance():
            raise forbidden("Akses ditolak — Anda tidak memiliki izin ini")
        class_id = (class_id or "").strip()
        try:
            uuid.UUID(class_id)
        except Exception as exc:  # noqa: BLE001
            raise bad_request("classId tidak valid") from exc
        try:
            date.fromisoformat((date_s or "").strip())
        except Exception as exc:  # noqa: BLE001
            raise bad_request("date harus YYYY-MM-DD") from exc
        session_id = (session_id or "").strip() or None
        if session_id is not None:
            try:
                uuid.UUID(session_id)
            except Exception as exc:  # noqa: BLE001
                raise bad_request("sessionId tidak valid") from exc
        if not audio_bytes:
            raise bad_request("Audio kosong")
        if content_type:
            ctype = content_type.split(";")[0].strip().lower()
            if ctype and ctype not in ALLOWED_AUDIO_MIME and not ctype.startswith("audio/"):
                raise bad_request("Tipe audio tidak didukung")

        if self.academic is None:
            raise service_unavailable("Layanan akademik tidak tersedia")
        cls = self.academic.get_class(auth.raw_token, class_id)
        if not cls:
            raise not_found("Kelas tidak ditemukan / di luar scope")
        school_id = str(cls.get("school_id") or "")
        if school_id and not auth.can_access_school(school_id):
            raise forbidden("Kelas tidak ditemukan / di luar scope")
        if session_id:
            session = self.academic.get_session(auth.raw_token, session_id)
            if not session or str(session.get("class_id")) != class_id:
                raise not_found("Sesi presensi tidak ditemukan di kelas ini")
        roster = self.academic.get_roster(auth.raw_token, class_id)
        if roster is None:
            raise not_found("Kelas tidak ditemukan / di luar scope")

        cfg = self._voice_config(auth, school_id)
        if not cfg["enabled"]:
            raise forbidden("Input presensi suara belum diaktifkan untuk sekolah ini")
        if cfg["require_consent"]:
            consented = self.platform.get_voice_consent(auth.raw_token, school_id) if self.platform is not None else False
            if not consented:
                raise forbidden("Persetujuan kebijakan suara sekolah belum dicatat oleh admin")
        max_mb = max(1, int(cfg["max_audio_mb"]))
        if len(audio_bytes) > max_mb * 1024 * 1024:
            raise payload_too_large(f"Ukuran audio maksimal {max_mb} MB")
        if self.limiter is not None:
            key = f"attendance_voice:{auth.org_id}:{auth.user_id}"
            if not self.limiter.allow(key, int(cfg["rate_per_minute"]), 60):
                raise ApiError(429, "RATE_LIMITED", "Terlalu banyak permintaan suara — coba lagi sebentar")
        max_seconds = max(5, int(cfg["max_audio_seconds"]))

        hints: list[str] = []
        for row in roster:
            full = str(row.get("full_name") or "").strip()
            preferred = str(row.get("preferred_name") or "").strip()
            if full:
                hints.append(full)
            if preferred:
                hints.append(preferred)
        try:
            tr = self.engine.transcribe(
                audio_bytes, content_type, language="id-ID", roster_hint=hints, max_seconds=max_seconds,
            )
        except SpeechError as exc:
            raise _speech_error(exc) from exc

        lexicon = cfg["lexicon"] if isinstance(cfg["lexicon"], dict) else None
        parsed = parse_attendance_transcript(
            tr.text, roster, min_score=float(cfg["match_min_score"]),
            margin=float(cfg["ambiguous_margin"]), lexicon=lexicon, language=tr.language,
        )
        parsed["durationMs"] = tr.duration_ms
        parsed["provider"] = tr.provider
        return parsed
