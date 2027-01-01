from __future__ import annotations

import json

import pytest

from app.features.videos import domain as vd


def test_video_domain_helpers():
    assert vd.video_content_type("materi.mp4", "video/mp4") == ("video/mp4", "mp4")
    assert vd.video_content_type("materi.webm", "application/octet-stream") == ("video/webm", "webm")
    assert vd.video_content_type("bukan.exe", "application/octet-stream") is None
    assert vd.sniff_video_bytes(b"\x00\x00\x00\x18ftypisom" + b"0" * 8, "mp4") is True
    assert vd.sniff_video_bytes(b"\x1a\x45\xdf\xa3" + b"0" * 12, "webm") is True
    assert vd.sniff_video_bytes(b"RIFF\x00\x00\x00\x00AVI " + b"0" * 8, "avi") is True
    assert vd.sniff_video_bytes(b"not a video at all", "mp4") is False
    assert vd.pick_renditions(360, "360,720,1080") == [360]
    assert vd.pick_renditions(720, "360,720,1080") == [360, 720]
    assert vd.pick_renditions(1080, "360,720,1080") == [360, 720, 1080]
    assert vd.pick_renditions(240, "360,720,1080") == [240]
    assert vd.bitrate_for(1080) == (5000, 5350)
    assert vd.bitrate_for(720) == (2500, 2675)
    assert vd.bitrate_for(360) == (800, 856)
    assert vd.bitrate_for(240) == (450, 500)


def test_serialize_video_row_and_asset_key():
    row = {
        "id": "vid-1", "org_id": "org-1", "school_id": "sch-1", "class_id": "cls-1",
        "subject_id": "sub-1", "teacher_id": "tea-1", "subdomain": "demo",
        "title": "Persamaan", "description": "desc", "status": "ready",
        "error_message": None, "original_filename": "a.mp4", "source_mime": "video/mp4",
        "source_key": "videos/org-1/vid-1/source.mp4", "size_bytes": 1234,
        "duration_seconds": 8.0, "width": 640, "height": 360,
        "segment_seconds": 6, "segments_count": 2, "processing_ms": 120,
        "hls_prefix": "videos/org-1/vid-1/hls", "thumbnail_key": "videos/org-1/vid-1/thumb.jpg",
        "renditions": [{"name": "360p", "height": 360, "width": 640, "bandwidth": 928000,
                        "playlist": "360p/index.m3u8", "segments": 2}],
        "created_at": "2027-01-01T00:00:00+00:00", "updated_at": "2027-01-01T00:00:01+00:00",
    }
    payload = vd.serialize_video_row(row, base_url="http://media.test", subdomain="demo",
                                     frontend_url="http://app.test")
    assert payload["id"] == "vid-1" and payload["status"] == "ready"
    assert payload["hls_url"] == "http://media.test/media/t/demo/videos/vid-1/master.m3u8"
    assert payload["mp4_url"].endswith("/media/t/demo/videos/vid-1/source")
    assert payload["thumbnail_url"].endswith("/thumb.jpg")
    assert payload["embed_url"] == "http://app.test/embed/video/vid-1"
    assert "<iframe" in payload["embed_code"]
    assert payload["renditions"][0]["playlist_url"].endswith("/360p/index.m3u8")
    assert payload["duration_seconds"] == 8.0 and payload["size_bytes"] == 1234

    row["status"] = "processing"
    row["thumbnail_key"] = None
    row["renditions"] = "[]"
    processing = vd.serialize_video_row(row, base_url="http://media.test", subdomain="demo")
    assert processing["hls_url"] is None and processing["thumbnail_url"] is None
    assert processing["renditions"] == []

    assert vd.asset_key(row, "") == ("videos/org-1/vid-1/hls/master.m3u8", "application/vnd.apple.mpegurl")
    assert vd.asset_key(row, "master.m3u8") == ("videos/org-1/vid-1/hls/master.m3u8", "application/vnd.apple.mpegurl")
    assert vd.asset_key(row, "source") == ("videos/org-1/vid-1/source.mp4", "video/mp4")
    assert vd.asset_key(row, "360p/seg_00000.ts") == ("videos/org-1/vid-1/hls/360p/seg_00000.ts", "video/mp2t")
    assert vd.asset_key(row, "360p/index.m3u8")[1] == "application/vnd.apple.mpegurl"
    with pytest.raises(FileNotFoundError):
        vd.asset_key({**row, "thumbnail_key": None}, "thumb.jpg")
    with pytest.raises(ValueError):
        vd.asset_key(row, "../secret")
    with pytest.raises(ValueError):
        vd.asset_key(row, "/etc/passwd")
