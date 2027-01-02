from __future__ import annotations

import io
import time
from pathlib import Path

import pytest

from tests.helpers import (
    CLASS, CLASS2, ORG, OTHER_ORG, SCHOOL, SUBJECT, SUBJECT2,
    auth, make_sample_video, token_owner, token_principal, token_student,
    token_teacher, token_teacher_other_school,
)


def _upload(client, token: str, path: Path, *, wait: bool = True,
            class_id: str = CLASS, subject_id: str | None = SUBJECT,
            title: str = "  Persamaan Linear  ", description: str = "Video uji"):
    with open(path, "rb") as fh:
        data: dict = {
            "classId": class_id, "title": title, "description": description,
            "file": (fh, path.name, "video/mp4"),
        }
        if subject_id:
            data["subjectId"] = subject_id
        return client.post(
            f"/videos{'?wait=true' if wait else ''}", headers=auth(token), data=data,
            content_type="multipart/form-data",
        )


@pytest.fixture(scope="module")
def sample_video_path(tmp_path_factory):
    p = tmp_path_factory.mktemp("video") / "sample.mp4"
    make_sample_video(p, seconds=5, size="640x360")
    return p


def test_video_upload_hls_streaming_embed_and_management(env, sample_video_path):
    client = env["client"]
    teacher = auth(token_teacher())
    owner = auth(token_owner())
    student = auth(token_student())

    # Auth guard.
    assert client.post("/videos", data={}, content_type="multipart/form-data").status_code == 401

    res = _upload(client, token_teacher(), sample_video_path)
    assert res.status_code == 200, res.get_json()
    video = res.get_json()
    video_id = video["id"]
    assert video["status"] == "ready", video
    assert video["title"] == "Persamaan Linear" and video["description"] == "Video uji"
    assert video["duration_seconds"] and video["duration_seconds"] >= 4.0
    assert video["segments_count"] >= 2, video
    assert video["segment_seconds"] == 2
    assert video["renditions"] and video["renditions"][0]["name"] == "360p"
    assert video["hls_url"].endswith(f"/media/t/demo/videos/{video_id}/master.m3u8")
    assert video["embed_url"].endswith(f"/embed/video/{video_id}")
    assert "<iframe" in video["embed_code"]
    assert video["thumbnail_url"].endswith("/thumb.jpg")
    assert video["school_id"] == SCHOOL and video["class_id"] == CLASS
    assert video["subject_id"] == SUBJECT and video["teacher_id"]

    # Stored artifacts.
    keys = env["storage"].list_keys(f"videos/{ORG}/{video_id}/")
    assert any(k.endswith("/source.mp4") for k in keys)
    assert any(k.endswith("/hls/master.m3u8") for k in keys)
    assert any(k.endswith("/hls/360p/index.m3u8") for k in keys)
    assert any(k.endswith("/thumb.jpg") for k in keys)
    assert len([k for k in keys if k.endswith(".ts")]) >= 2

    # Public meta + streaming master/playlist/segment/range/thumb/source.
    meta = client.get(f"/media/t/demo/videos/{video_id}/meta")
    assert meta.status_code == 200
    meta_json = meta.get_json()
    assert meta_json["title"] == "Persamaan Linear"
    assert meta_json["hls_url"].endswith("/master.m3u8")
    assert meta_json["renditions"][0]["playlist_url"].endswith("/360p/index.m3u8")
    assert client.get(f"/media/t/wrong/videos/{video_id}/meta").status_code == 404
    assert client.get("/media/t/demo/videos/00000000-0000-4000-8000-000000000000/meta").status_code == 404
    assert client.get("/media/t/demo/videos/not-a-uuid/meta").status_code == 404

    master = client.get(f"/media/t/demo/videos/{video_id}")
    assert master.status_code == 200, master.data[:200]
    assert "#EXT-X-STREAM-INF" in master.get_data(as_text=True)
    assert "360p/index.m3u8" in master.get_data(as_text=True)
    assert "mpegurl" in master.headers["Content-Type"]

    playlist_url = video["renditions"][0]["playlist_url"]
    playlist_path = "/" + playlist_url.split("/", 3)[3]
    playlist = client.get(playlist_path)
    assert playlist.status_code == 200, playlist.data[:200]
    playlist_text = playlist.get_data(as_text=True)
    assert "#EXTINF" in playlist_text and "seg_00000.ts" in playlist_text
    seg_names = [ln.strip() for ln in playlist_text.splitlines() if ln.strip().endswith(".ts")]
    assert len(seg_names) >= 2
    seg_path = playlist_path.rsplit("/", 1)[0] + "/" + seg_names[0]
    seg = client.get(seg_path)
    assert seg.status_code == 200 and seg.headers["Content-Type"].startswith("video/mp2t")
    assert len(seg.data) > 100
    rng = client.get(seg_path, headers={"Range": "bytes=0-99"})
    assert rng.status_code == 206
    assert rng.headers["Content-Range"].startswith("bytes 0-99/")
    assert len(rng.data) == 100
    assert client.get(seg_path, headers={"Range": "bytes=999999-1000000"}).status_code == 416

    thumb = client.get(f"/media/t/demo/videos/{video_id}/thumb.jpg")
    assert thumb.status_code == 200 and thumb.headers["Content-Type"].startswith("image/jpeg")
    source = client.get(f"/media/t/demo/videos/{video_id}/source")
    assert source.status_code == 200 and source.headers["Content-Type"].startswith("video/mp4")
    # Traversal/invalid asset rejected.
    assert client.get(f"/media/t/demo/videos/{video_id}/../source").status_code in (404, 400)
    assert client.get(f"/media/t/demo/videos/{video_id}/%2e%2e/source").status_code == 404

    # Management list/get/update/delete.
    listed = client.get(f"/api/v1/media/videos?class_id={CLASS}", headers=teacher)
    assert listed.status_code == 200 and any(v["id"] == video_id for v in listed.get_json())
    assert client.get(f"/api/v1/media/videos?class_id={CLASS2}", headers=teacher).get_json() == []
    detail = client.get(f"/api/v1/media/videos/{video_id}", headers=teacher)
    assert detail.status_code == 200 and detail.get_json()["id"] == video_id
    patched = client.patch(f"/api/v1/media/videos/{video_id}", headers=teacher,
                           json={"title": "Persamaan Linear (Revisi)", "description": "Baru"})
    assert patched.status_code == 200
    assert patched.get_json()["title"] == "Persamaan Linear (Revisi)"
    assert patched.get_json()["description"] == "Baru"
    assert client.put(f"/api/v1/media/videos/{video_id}", headers=student,
                      json={"title": "X"}).status_code == 403
    assert client.get(f"/api/v1/media/videos/{video_id}",
                      headers=auth(token_teacher_other_school())).status_code == 404
    assert client.get("/api/v1/media/videos?class_id=" + CLASS,
                      headers=auth(token_teacher_other_school())).get_json() == []

    # Failed processing row can be retried to ready.
    env["repo"].update_status(video_id, "failed", "simulasi gagal")
    retry = client.post(f"/videos/{video_id}/retry?wait=true", headers=teacher)
    assert retry.status_code == 200, retry.get_json()
    assert retry.get_json()["status"] == "ready" and retry.get_json()["error_message"] is None
    assert client.post(f"/videos/{video_id}/retry?wait=true", headers=student).status_code == 403
    assert client.post("/videos/00000000-0000-4000-8000-000000000000/retry", headers=teacher).status_code == 404

    # Background (wait=false) processing completes eventually.
    background = _upload(client, token_principal(), sample_video_path, title="Video Background")
    assert background.status_code in (200, 202), background.get_json()
    bg_id = background.get_json()["id"]
    deadline = time.time() + 25
    bg_ready = False
    while time.time() < deadline:
        row = env["repo"].get_video(ORG, bg_id)
        if row and row["status"] == "ready":
            bg_ready = True
            break
        if row and row["status"] == "failed":
            raise AssertionError(f"background video failed: {row.get('error_message')}")
        time.sleep(0.1)
    assert bg_ready, "background video processing did not finish"

    # Delete cleans metadata + storage.
    deleted = client.delete(f"/api/v1/media/videos/{video_id}", headers=owner)
    assert deleted.status_code == 200 and deleted.get_json() == {"ok": True}
    assert env["repo"].get_video(ORG, video_id) is None
    assert env["storage"].list_keys(f"videos/{ORG}/{video_id}/") == []
    assert client.get(f"/media/t/demo/videos/{video_id}/meta").status_code == 404
    assert client.delete(f"/api/v1/media/videos/{video_id}", headers=owner).status_code == 404


def test_video_validation_failures_and_processing_error(env, sample_video_path):
    client = env["client"]
    teacher = auth(token_teacher())
    student = auth(token_student())

    assert client.post("/videos?wait=true", headers=student,
                       data={"classId": CLASS, "title": "X", "file": (io.BytesIO(sample_video_path.read_bytes()), "a.mp4")},
                       content_type="multipart/form-data").status_code == 403
    assert _upload(client, token_teacher(), sample_video_path, class_id="bad").status_code == 400
    assert _upload(client, token_teacher(), sample_video_path,
                   class_id="33333333-3333-4333-8333-333333333399").status_code == 404
    assert _upload(client, token_teacher(), sample_video_path, class_id=CLASS2).status_code == 404
    assert _upload(client, token_teacher(), sample_video_path, subject_id="bad").status_code == 400
    assert _upload(client, token_teacher(), sample_video_path,
                   subject_id="44444444-4444-4444-8444-444444444449").status_code == 400
    assert _upload(client, token_teacher(), sample_video_path, title="  ").status_code == 400
    assert _upload(client, token_teacher(), sample_video_path, title="x" * 201).status_code == 400

    # Unsupported type / magic / empty.
    cmd = lambda **kw: client.post("/videos?wait=true", headers=teacher, data=kw, content_type="multipart/form-data")
    assert cmd(**{"classId": CLASS, "title": "X"}).status_code == 400
    assert client.post(
        "/videos?wait=true", headers=teacher,
        data={"classId": CLASS, "title": "X", "file": (io.BytesIO(b"hello"), "a.exe")},
        content_type="multipart/form-data",
    ).status_code == 400
    assert client.post(
        "/videos?wait=true", headers=teacher,
        data={"classId": CLASS, "title": "X", "file": (io.BytesIO(b"0" * 100), "a.mp4")},
        content_type="multipart/form-data",
    ).status_code == 400
    assert client.post(
        "/videos?wait=true", headers=teacher,
        data={"classId": CLASS, "title": "X", "file": (io.BytesIO(b""), "a.mp4")},
        content_type="multipart/form-data",
    ).status_code == 400

    # Oversize via config override (1 MB).
    old_mb = env["cfg"].video_max_upload_mb
    env["cfg"].video_max_upload_mb = 1
    try:
        big = client.post(
            "/videos?wait=true", headers=teacher,
            data={"classId": CLASS, "title": "Big", "file": (io.BytesIO(b"x" * (1024 * 1024 + 10)), "a.mp4")},
            content_type="multipart/form-data",
        )
        assert big.status_code == 413
    finally:
        env["cfg"].video_max_upload_mb = old_mb

    # Valid container magic but unreadable media -> ffprobe fails and status failed.
    bad_video = b"\x00\x00\x00\x18ftypisom" + b"not-a-real-video" * 20
    res = client.post(
        "/videos?wait=true", headers=teacher,
        data={"classId": CLASS, "title": "Rusak", "file": (io.BytesIO(bad_video), "rusak.mp4")},
        content_type="multipart/form-data",
    )
    assert res.status_code == 202, res.get_json()
    payload = res.get_json()
    assert payload["status"] == "failed" and payload["error_message"]
    assert env["repo"].get_video(ORG, payload["id"])["status"] == "failed"

    # Processing row blocks non-ready streaming with 409.
    row = env["repo"].get_video(ORG, payload["id"])
    row["hls_prefix"] = f"videos/{ORG}/{payload['id']}/hls"
    env["repo"].videos[payload["id"]] = row
    env["repo"].update_status(payload["id"], "processing")
    conflict = client.get(f"/media/t/demo/videos/{payload['id']}/360p/index.m3u8")
    assert conflict.status_code == 409 and conflict.get_json()["error"]["code"] == "VIDEO_PROCESSING"
