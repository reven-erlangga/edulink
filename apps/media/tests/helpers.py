from __future__ import annotations

import base64
import hashlib
import hmac
import io
import json
import math
import struct
import subprocess
import time
import wave
from pathlib import Path
from typing import Any

from app.auth import AuthUser
from app.config import Config
from app.errors import service_unavailable
from app.features.videos.repository import MemoryVideoRepository
from app.integrations import RateLimiter
from app.storage import MemoryStorage

SECRET = "test-media-secret"
ORG = "11111111-1111-4111-8111-111111111111"
OTHER_ORG = "11111111-1111-4111-8111-111111111112"
SCHOOL = "22222222-2222-4222-8222-222222222222"
OTHER_SCHOOL = "22222222-2222-4222-8222-222222222223"
CLASS = "33333333-3333-4333-8333-333333333331"
CLASS2 = "33333333-3333-4333-8333-333333333332"
SUBJECT = "44444444-4444-4444-8444-444444444441"
SUBJECT2 = "44444444-4444-4444-8444-444444444442"
OWNER_ID = "55555555-5555-4555-8555-555555555551"
PRINCIPAL_ID = "55555555-5555-4555-8555-555555555552"
TEACHER_ID = "55555555-5555-4555-8555-555555555553"
STUDENT_ID = "55555555-5555-4555-8555-555555555554"
STU1 = "66666666-6666-4666-8666-666666666661"
STU2 = "66666666-6666-4666-8666-666666666662"
STU3 = "66666666-6666-4666-8666-666666666663"
STU4 = "66666666-6666-4666-8666-666666666664"
STU5 = "66666666-6666-4666-8666-666666666665"
SESSION = "77777777-7777-4777-8777-777777777771"


def sign_token(user_id: str, org_id: str = ORG, roles: list[str] | None = None,
               schools: list[str] | None = None, classes: list[str] | None = None,
               tenant: str = "demo", secret: str = SECRET, exp_delta: int = 3600,
               issuer: str = "edulink", aud: str | None = None) -> str:
    def b64(raw: bytes) -> str:
        return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()

    header = b64(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
    claims: dict[str, Any] = {
        "sub": user_id, "org_id": org_id, "iss": issuer, "name": "Test User",
        "roles": roles or ["owner"], "schools": schools if schools is not None else [SCHOOL],
        "classes": classes or [], "tenant": tenant, "exp": int(time.time()) + exp_delta,
    }
    if aud:
        claims["aud"] = aud
    payload = b64(json.dumps(claims, separators=(",", ":")).encode())
    sig = base64.urlsafe_b64encode(
        hmac.new(secret.encode(), f"{header}.{payload}".encode(), hashlib.sha256).digest()
    ).rstrip(b"=").decode()
    return f"{header}.{payload}.{sig}"


def token_owner(org: str = ORG, tenant: str = "demo") -> str:
    return sign_token(OWNER_ID, org, ["owner"], [SCHOOL], tenant=tenant)


def token_teacher(org: str = ORG, schools: list[str] | None = None) -> str:
    return sign_token(TEACHER_ID, org, ["teacher"], schools if schools is not None else [SCHOOL], [CLASS])


def token_teacher_other_school(org: str = ORG) -> str:
    return sign_token(TEACHER_ID, org, ["teacher"], [OTHER_SCHOOL], [CLASS2])


def token_principal(org: str = ORG) -> str:
    return sign_token(PRINCIPAL_ID, org, ["principal"], [SCHOOL])


def token_student(org: str = ORG) -> str:
    return sign_token(STUDENT_ID, org, ["student"], [SCHOOL])


def auth(token: str) -> dict[str, str]:
    return {"Authorization": f"Bearer {token}"}


class FakeAcademic:
    def __init__(self) -> None:
        self.fail = False
        self.classes: dict[str, dict[str, Any]] = {
            CLASS: {"id": CLASS, "school_id": SCHOOL, "name": "7A", "homeroom_teacher_id": TEACHER_ID},
            CLASS2: {"id": CLASS2, "school_id": OTHER_SCHOOL, "name": "7B", "homeroom_teacher_id": TEACHER_ID},
        }
        self.subjects: set[str] = {SUBJECT, SUBJECT2}
        self.rosters: dict[str, list[dict[str, Any]]] = {
            CLASS: [
                {"id": STU1, "full_name": "Budi Sutanto", "preferred_name": None, "nis": "001"},
                {"id": STU2, "full_name": "Siti Aminah", "preferred_name": None, "nis": "002"},
                {"id": STU3, "full_name": "Andi Pratama", "preferred_name": None, "nis": "003"},
                {"id": STU4, "full_name": "Dedi Kurniawan", "preferred_name": None, "nis": "004"},
                {"id": STU5, "full_name": "Muhammad Rizky", "preferred_name": "Rizky", "nis": "005"},
            ],
            CLASS2: [],
        }
        self.sessions: dict[str, dict[str, Any]] = {
            SESSION: {"id": SESSION, "class_id": CLASS, "session_date": "2026-12-20"},
        }

    def get_class(self, token: str, class_id: str) -> dict[str, Any] | None:
        if self.fail:
            raise service_unavailable("Layanan akademik tidak tersedia")
        row = self.classes.get(class_id)
        return dict(row) if row else None

    def subject_exists(self, token: str, subject_id: str) -> bool:
        if self.fail:
            raise service_unavailable("Layanan akademik tidak tersedia")
        return subject_id in self.subjects

    def get_roster(self, token: str, class_id: str) -> list[dict[str, Any]] | None:
        if self.fail:
            raise service_unavailable("Layanan akademik tidak tersedia")
        if class_id not in self.classes:
            return None
        return [dict(x) for x in self.rosters.get(class_id, [])]

    def get_session(self, token: str, session_id: str) -> dict[str, Any] | None:
        if self.fail:
            raise service_unavailable("Layanan akademik tidak tersedia")
        row = self.sessions.get(session_id)
        return dict(row) if row else None


class FakePlatform:
    def __init__(self) -> None:
        self.configs: dict[str, dict[str, Any]] = {
            SCHOOL: {
                "attendance.voice_enabled": True,
                "attendance.voice_require_consent": False,
                "attendance.voice_max_audio_mb": 5,
                "attendance.voice_max_audio_seconds": 30,
                "attendance.voice_rate_per_minute": 10,
                "attendance.voice_match_min_score": 0.72,
                "attendance.voice_ambiguous_margin": 0.08,
            },
        }
        self.consents: dict[str, bool] = {SCHOOL: False}

    def get_config(self, token: str, school_id: str | None = None) -> dict[str, Any]:
        return dict(self.configs.get(school_id or "", {}))

    def get_voice_consent(self, token: str, school_id: str) -> bool:
        return bool(self.consents.get(school_id))


def sample_wav(seconds: float = 1.0) -> bytes:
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


def sample_png() -> bytes:
    return b"\x89PNG\r\n\x1a\n" + b"\x00" * 64


def sample_pdf() -> bytes:
    return b"%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n"


def data_url(mime: str, raw: bytes) -> str:
    return f"data:{mime};base64," + base64.b64encode(raw).decode()


def make_sample_video(path: Path, seconds: int = 4, size: str = "640x360") -> None:
    subprocess.run([
        "ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
        "-f", "lavfi", "-i", f"testsrc=size={size}:rate=24",
        "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
        "-t", str(seconds), "-c:v", "libx264", "-preset", "ultrafast",
        "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", str(path),
    ], check=True)


def build_test_env(config: Config | None = None) -> dict[str, Any]:
    from app.features.speech.stt import SttEngine
    from app.features.speech.service import SpeechService
    from app.features.uploads.service import UploadService
    from app.features.videos.service import VideoService
    from app.main import create_app
    from app.storage import MemoryStorage

    cfg = config or Config(
        host="127.0.0.1", port=0, db_store="memory", jwt_secret=SECRET,
        jwt_issuer="edulink", storage_driver="memory",
        stt_provider="stub", stt_stub_text="Budi sakit, Siti izin, sisanya hadir",
        video_hls_segment_seconds=2,
    )
    repo = MemoryVideoRepository()
    storage = MemoryStorage()
    academic = FakeAcademic()
    platform = FakePlatform()
    limiter = RateLimiter()
    stt = SttEngine(cfg)
    app = create_app(cfg, repo=repo, storage=storage, academic=academic, platform=platform,
                     stt_engine=stt, limiter=limiter)
    app.config.update(TESTING=True)
    return {
        "cfg": cfg, "repo": repo, "storage": storage, "academic": academic,
        "platform": platform, "limiter": limiter, "stt": stt, "app": app,
        "client": app.test_client(), "extensions": app.extensions,
        "upload": app.extensions["upload_service"],
        "speech": app.extensions["speech_service"],
        "video": app.extensions["video_service"],
    }
