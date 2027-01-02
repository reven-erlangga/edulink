from __future__ import annotations

import os
import uuid
from datetime import datetime, timezone

import pytest

from app.features.videos.postgres_repository import PostgresVideoRepository

pytestmark = pytest.mark.skipif(not os.getenv("MEDIA_E2E_DATABASE_URL"), reason="MEDIA_E2E_DATABASE_URL not set")

ORG = "11111111-1111-4111-8111-111111111111"
OTHER_ORG = "11111111-1111-4111-8111-111111111112"
SCHOOL = "22222222-2222-4222-8222-222222222222"
CLASS = "33333333-3333-4333-8333-333333333331"
SUBJECT = "44444444-4444-4444-8444-444444444441"
TEACHER = "55555555-5555-4555-8555-555555555553"


def test_postgres_video_repository_crud_and_processing_state():
    repo = PostgresVideoRepository(os.environ["MEDIA_E2E_DATABASE_URL"])
    repo._exec("TRUNCATE vid CASCADE")
    try:
        repo.ping()
        now = datetime.now(timezone.utc)
        vid = str(uuid.uuid4())
        row = {
            "id": vid, "org_id": ORG, "school_id": SCHOOL, "class_id": CLASS,
            "subject_id": SUBJECT, "teacher_id": TEACHER, "subdomain": "demo",
            "title": "Video Uji", "description": "desc", "original_filename": "a.mp4",
            "source_mime": "video/mp4", "source_key": f"videos/{ORG}/{vid}/source.mp4",
            "status": "processing", "error_message": None, "duration_seconds": None,
            "width": None, "height": None, "size_bytes": 1234,
            "hls_prefix": f"videos/{ORG}/{vid}/hls", "thumbnail_key": None,
            "renditions": [], "segments_count": 0, "segment_seconds": 6,
            "processing_ms": None, "created_at": now, "updated_at": now,
        }
        repo.insert_video(row)
        got = repo.get_video(ORG, vid)
        assert got and got["id"] == vid and got["title"] == "Video Uji"
        assert got["renditions"] == [] and got["status"] == "processing"
        assert repo.get_video(OTHER_ORG, vid) is None
        assert repo.get_public_video("demo", vid)["id"] == vid
        assert repo.get_public_video("other", vid) is None
        assert len(repo.list_videos(ORG, CLASS)) == 1
        assert repo.list_videos(ORG, "33333333-3333-4333-8333-333333333399") == []

        repo.update_status(vid, "failed", "boom")
        failed = repo.get_video(ORG, vid)
        assert failed["status"] == "failed" and failed["error_message"] == "boom"

        manifest = {
            "duration_seconds": 5.0, "width": 640, "height": 360,
            "renditions": [{"name": "360p", "height": 360, "width": 640,
                            "bandwidth": 928000, "playlist": "360p/index.m3u8", "segments": 3}],
            "segments_count": 3, "segment_seconds": 2,
            "hls_prefix": f"videos/{ORG}/{vid}/hls",
            "thumbnail_key": f"videos/{ORG}/{vid}/thumb.jpg", "processing_ms": 250,
        }
        repo.update_ready(vid, manifest)
        ready = repo.get_video(ORG, vid)
        assert ready["status"] == "ready" and ready["error_message"] is None
        assert ready["duration_seconds"] == 5.0 and ready["segments_count"] == 3
        assert ready["thumbnail_key"].endswith("thumb.jpg")
        assert ready["renditions"][0]["name"] == "360p"

        updated = repo.update_meta(ORG, vid, "Judul Baru", "Deskripsi Baru")
        assert updated["title"] == "Judul Baru" and updated["description"] == "Deskripsi Baru"
        assert repo.update_meta(OTHER_ORG, vid, "X", "Y") is None
        assert repo.delete_video(OTHER_ORG, vid) is False
        assert repo.delete_video(ORG, vid) is True
        assert repo.get_video(ORG, vid) is None
    finally:
        repo.close()
