from __future__ import annotations

import json

from flask import Blueprint, current_app, g, jsonify, request

from app.errors import bad_request, validation

speech_bp = Blueprint("speech", __name__)


def _service():
    return current_app.extensions["speech_service"]


def _audio_file(req) -> tuple[bytes, str | None, str]:
    upload = req.files.get("audio") or req.files.get("file")
    if upload is None:
        if (req.mimetype or "").startswith("multipart/"):
            raise bad_request("Field audio wajib diisi")
        raw = req.get_data()
        if not raw:
            raise bad_request("Field audio wajib diisi")
        return raw, req.content_type, "audio"
    return upload.read(), upload.mimetype, upload.filename or "audio"


def _roster_hint(req) -> list[str] | None:
    raw = req.form.get("roster_hint") or req.form.get("roster") or req.args.get("roster_hint")
    if not raw:
        return None
    if isinstance(raw, str):
        text = raw.strip()
        if text.startswith("["):
            try:
                data = json.loads(text)
                if isinstance(data, list):
                    return [str(x) for x in data if str(x).strip()]
            except ValueError:
                pass
        return [part.strip() for part in text.split(",") if part.strip()]
    return None


@speech_bp.post("/api/v1/media/speech/transcribe")
def transcribe_speech():
    audio_bytes, content_type, _ = _audio_file(request)
    language = request.form.get("language") or request.args.get("language") or "id-ID"
    max_seconds_raw = request.form.get("max_seconds") or request.args.get("max_seconds")
    max_seconds = None
    if max_seconds_raw:
        try:
            max_seconds = int(max_seconds_raw)
        except ValueError as exc:
            raise validation("max_seconds harus berupa angka") from exc
    return jsonify(_service().transcribe(
        g.auth, audio_bytes, content_type, language=language,
        roster_hint=_roster_hint(request), max_seconds=max_seconds,
    ))


@speech_bp.post("/attendance/voice")
def attendance_voice():
    audio_bytes, content_type, filename = _audio_file(request)
    class_id = str(request.form.get("classId") or request.form.get("class_id") or "").strip()
    date_s = str(request.form.get("date") or "").strip()
    session_id = str(request.form.get("sessionId") or request.form.get("session_id") or "").strip() or None
    return jsonify(_service().attendance_voice(
        g.auth, class_id, date_s, session_id, audio_bytes, content_type, filename,
    ))
