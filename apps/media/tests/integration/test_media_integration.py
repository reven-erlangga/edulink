from __future__ import annotations

import io
import os
import shutil
import tempfile
import threading
import time
from pathlib import Path
from urllib.parse import urlparse

import pytest
import requests
from flask import Flask, jsonify, request
from werkzeug.serving import make_server

from app.config import Config
from app.features.videos.postgres_repository import PostgresVideoRepository
from app.main import create_app
from tests.helpers import (
    CLASS, CLASS2, ORG, OTHER_ORG, SCHOOL, SECRET, SESSION, STU1, STU2, SUBJECT,
    auth, data_url, make_sample_video, sample_pdf, sample_png, sample_wav, token_owner,
    token_student, token_teacher, token_teacher_other_school,
)

pytestmark = pytest.mark.skipif(not os.getenv("MEDIA_E2E_DATABASE_URL"), reason="MEDIA_E2E_DATABASE_URL not set")


def free_server(app):
    server = make_server("127.0.0.1", 0, app, threaded=True)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    return server, thread, f"http://127.0.0.1:{server.server_port}"


def wait_ready(base: str) -> None:
    for _ in range(100):
        try:
            if requests.get(base + "/healthz", timeout=1).status_code == 200:
                return
        except Exception:
            pass
        time.sleep(0.05)
    raise RuntimeError("Media service not ready")


def make_stubs():
    academic_app = Flask("academic-stub")

    @academic_app.get("/api/v1/classes/<class_id>")
    def get_class(class_id):
        if class_id == CLASS:
            return jsonify({"detail": {"id": CLASS, "school_id": SCHOOL, "name": "7A"}})
        if class_id == CLASS2:
            return jsonify({"detail": {"id": CLASS2, "school_id": "22222222-2222-4222-8222-222222222223", "name": "7B"}})
        return jsonify({"error": {"code": "NOT_FOUND", "message": "not found"}}), 404

    @academic_app.get("/api/v1/subjects")
    def subjects():
        return jsonify({"items": [{"id": SUBJECT, "code": "MTK", "name": "Matematika"}]})

    @academic_app.get("/api/v1/attendance/classes/<class_id>/roster")
    def roster(class_id):
        if class_id != CLASS:
            return jsonify({"error": {"code": "NOT_FOUND", "message": "not found"}}), 404
        return jsonify({"items": [
            {"student_id": STU1, "full_name": "Budi Sutanto", "nis": "001"},
            {"student_id": STU2, "full_name": "Siti Aminah", "nis": "002"},
        ]})

    @academic_app.get("/api/v1/attendance/sessions/<session_id>")
    def session(session_id):
        if session_id == SESSION:
            return jsonify({"id": SESSION, "class_id": CLASS, "session_date": "2026-12-20"})
        return jsonify({"error": {"code": "NOT_FOUND", "message": "not found"}}), 404

    platform_app = Flask("platform-stub")

    @platform_app.get("/api/v1/school-settings/config")
    def config():
        return jsonify({"items": [
            {"key": "attendance.voice_enabled", "value": True},
            {"key": "attendance.voice_require_consent", "value": False},
            {"key": "attendance.voice_max_audio_mb", "value": 5},
            {"key": "attendance.voice_max_audio_seconds", "value": 30},
            {"key": "attendance.voice_rate_per_minute", "value": 10},
            {"key": "attendance.voice_match_min_score", "value": 0.72},
            {"key": "attendance.voice_ambiguous_margin", "value": 0.08},
            {"key": "storage.material_max_upload_mb", "value": 25},
            {"key": "storage.video_max_upload_mb", "value": 512},
            {"key": "video.hls_segment_seconds", "value": 2},
            {"key": "video.rendition_heights", "value": "360,720"},
        ]})

    @platform_app.get("/api/v1/school-settings/voice-consent/<school_id>")
    def voice_consent(school_id):
        return jsonify({"school_id": school_id, "consented": True, "policy_version": "v1"})

    return academic_app, platform_app


def test_media_integration_with_postgres_fs_storage_ffmpeg_and_service_stubs(tmp_path):
    if not shutil.which("ffmpeg") or not shutil.which("ffprobe"):
        pytest.skip("ffmpeg/ffprobe tidak tersedia")
    academic_app, platform_app = make_stubs()
    acad_srv, acad_thread, acad_url = free_server(academic_app)
    plat_srv, plat_thread, plat_url = free_server(platform_app)
    storage_dir = tmp_path / "storage"
    sample_video = tmp_path / "sample.mp4"
    make_sample_video(sample_video, seconds=5, size="640x360")

    cfg = Config(
        host="127.0.0.1", port=0, db_store="postgres",
        database_url=os.environ["MEDIA_E2E_DATABASE_URL"], jwt_secret=SECRET,
        jwt_issuer="edulink", storage_driver="fs", storage_dir=str(storage_dir),
        stt_provider="stub", stt_stub_text="Budi sakit, sisanya hadir",
        academic_url=acad_url, platform_url=plat_url, gateway_timeout_seconds=3,
        video_hls_segment_seconds=2,
    )
    repo = PostgresVideoRepository(cfg.database_url)
    repo._exec("TRUNCATE vid CASCADE")
    app = create_app(cfg, repo=repo)
    media_srv, media_thread, base = free_server(app)
    try:
        wait_ready(base)
        teacher = token_teacher()
        owner = token_owner()
        student = token_student()
        assert requests.get(base + "/uploads/avatar", timeout=2).status_code in (401, 405)
        assert requests.post(base + "/uploads/avatar", json={}, timeout=2).status_code == 401

        # ── Uploads through HTTP + FS object storage ──────────────────────
        png = sample_png()
        av = requests.post(base + "/uploads/avatar", headers=auth(teacher),
                           json={"dataUrl": data_url("image/png", png)}, timeout=3)
        assert av.status_code == 200, av.text
        av_body = av.json()
        av_path = urlparse(av_body["url"]).path
        got_av = requests.get(base + av_path, timeout=3)
        assert got_av.status_code == 200 and got_av.content == png
        rng_av = requests.get(base + av_path, headers={"Range": "bytes=0-7"}, timeout=3)
        assert rng_av.status_code == 206 and rng_av.content == png[:8]
        assert (storage_dir / av_body["key"]).is_file()

        logo = requests.post(base + "/uploads/logo", headers=auth(teacher),
                             json={"dataUrl": data_url("image/png", png)}, timeout=3)
        assert logo.status_code == 200 and logo.json()["key"].startswith("logos/")

        chat = requests.post(base + "/uploads/chat", headers=auth(teacher), json={
            "dataUrl": data_url("application/pdf", sample_pdf()), "name": "surat.pdf",
        }, timeout=3)
        assert chat.status_code == 200, chat.text
        chat_body = chat.json()
        assert requests.get(base + urlparse(chat_body["url"]).path, timeout=3).content == sample_pdf()

        att = requests.post(base + "/uploads/attendance", headers=auth(teacher), json={
            "dataUrl": data_url("image/png", png), "name": "bukti.png",
        }, timeout=3)
        assert att.status_code == 200 and att.json()["key"].startswith("attendance/")
        assert requests.post(base + "/uploads/attendance", headers=auth(student),
                             json={"dataUrl": data_url("image/png", png)}, timeout=3).status_code == 403

        pdf = sample_pdf()
        mat = requests.post(base + "/uploads/material", headers=auth(teacher),
                            files={"file": ("modul.pdf", pdf, "application/pdf")}, timeout=5)
        assert mat.status_code == 200, mat.text
        mat_body = mat.json()
        assert mat_body["key"].startswith("materials/")
        assert requests.get(base + urlparse(mat_body["url"]).path, timeout=3).content == pdf
        assert (storage_dir / mat_body["key"]).is_file()

        # ── Speech transcription + attendance voice parser via stubs ─────
        wav = sample_wav(1.0)
        tr = requests.post(base + "/api/v1/media/speech/transcribe", headers=auth(teacher),
                           files={"audio": ("voice.wav", wav, "audio/wav")}, timeout=10)
        assert tr.status_code == 200, tr.text
        assert tr.json()["text"] == "Budi sakit, sisanya hadir" and tr.json()["provider"] == "stub"

        voice = requests.post(
            base + "/attendance/voice", headers=auth(teacher),
            data={"classId": CLASS, "date": "2026-12-20", "sessionId": SESSION},
            files={"audio": ("voice.wav", wav, "audio/wav")}, timeout=10,
        )
        assert voice.status_code == 200, voice.text
        body = voice.json()
        assert body["transcript"].startswith("Budi sakit")
        props = {p["studentName"]: p for p in body["proposals"]}
        assert props["Budi Sutanto"]["status"] == "sakit"
        assert props["Siti Aminah"]["status"] == "hadir"
        assert requests.post(
            base + "/attendance/voice", headers=auth(student),
            data={"classId": CLASS, "date": "2026-12-20"},
            files={"audio": ("voice.wav", wav, "audio/wav")}, timeout=10,
        ).status_code == 403

        # ── Video upload + real ffmpeg HLS + FS storage + Postgres ───────
        with open(sample_video, "rb") as fh:
            up = requests.post(
                base + "/videos?wait=true", headers=auth(teacher),
                data={"classId": CLASS, "subjectId": SUBJECT, "title": "E2E HLS", "description": "Uji"},
                files={"file": ("sample.mp4", fh, "video/mp4")}, timeout=120,
            )
        assert up.status_code == 200, up.text
        video = up.json()
        video_id = video["id"]
        assert video["status"] == "ready", video
        assert video["duration_seconds"] >= 4.0 and video["segments_count"] >= 2
        assert video["segment_seconds"] == 2
        assert video["renditions"][0]["name"] == "360p"
        row = repo.get_video(ORG, video_id)
        assert row and row["status"] == "ready" and row["segments_count"] >= 2
        hls_dir = storage_dir / "videos" / ORG / video_id
        assert (hls_dir / "hls" / "master.m3u8").is_file()
        assert (hls_dir / "hls" / "360p" / "index.m3u8").is_file()
        assert list((hls_dir / "hls" / "360p").glob("*.ts"))
        assert (hls_dir / "thumb.jpg").is_file()

        meta = requests.get(f"{base}/media/t/demo/videos/{video_id}/meta", timeout=3)
        assert meta.status_code == 200 and meta.json()["title"] == "E2E HLS"
        assert requests.get(f"{base}/media/t/other/videos/{video_id}/meta", timeout=3).status_code == 404
        master = requests.get(f"{base}/media/t/demo/videos/{video_id}/master.m3u8", timeout=3)
        assert master.status_code == 200
        assert "#EXT-X-STREAM-INF" in master.text and "360p/index.m3u8" in master.text
        playlist = requests.get(f"{base}/media/t/demo/videos/{video_id}/360p/index.m3u8", timeout=3)
        assert playlist.status_code == 200 and "#EXTINF" in playlist.text
        seg_name = next(ln.strip() for ln in playlist.text.splitlines() if ln.strip().endswith(".ts"))
        seg = requests.get(f"{base}/media/t/demo/videos/{video_id}/360p/{seg_name}", timeout=5)
        assert seg.status_code == 200 and len(seg.content) > 100
        seg_range = requests.get(
            f"{base}/media/t/demo/videos/{video_id}/360p/{seg_name}",
            headers={"Range": "bytes=0-99"}, timeout=5,
        )
        assert seg_range.status_code == 206 and len(seg_range.content) == 100
        assert seg_range.headers["content-range"].startswith("bytes 0-99/")
        assert requests.get(f"{base}/media/t/demo/videos/{video_id}/thumb.jpg", timeout=3).status_code == 200
        assert requests.get(f"{base}/media/t/demo/videos/{video_id}/source", timeout=10).status_code == 200

        listed = requests.get(base + f"/api/v1/media/videos?class_id={CLASS}", headers=auth(teacher), timeout=3)
        assert listed.status_code == 200 and listed.json()[0]["id"] == video_id
        assert requests.get(base + f"/api/v1/media/videos/{video_id}",
                            headers=auth(token_teacher_other_school()), timeout=3).status_code == 404
        patched = requests.patch(base + f"/api/v1/media/videos/{video_id}", headers=auth(owner),
                                 json={"title": "E2E HLS Revisi"}, timeout=3)
        assert patched.status_code == 200 and patched.json()["title"] == "E2E HLS Revisi"

        # Retry (persisted failed status -> ready) then delete cleans both DB + FS.
        repo.update_status(video_id, "failed", "simulasi")
        retry = requests.post(base + f"/videos/{video_id}/retry?wait=true", headers=auth(teacher), timeout=120)
        assert retry.status_code == 200 and retry.json()["status"] == "ready"
        deleted = requests.delete(base + f"/api/v1/media/videos/{video_id}", headers=auth(teacher), timeout=5)
        assert deleted.status_code == 200 and deleted.json() == {"ok": True}
        assert repo.get_video(ORG, video_id) is None
        assert not hls_dir.exists()
    finally:
        media_srv.shutdown()
        media_thread.join(timeout=2)
        acad_srv.shutdown()
        acad_thread.join(timeout=2)
        plat_srv.shutdown()
        plat_thread.join(timeout=2)
        repo.close()
