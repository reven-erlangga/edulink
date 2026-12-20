"""Serialisasi video pembelajaran + URL streaming/embed (dipakai GraphQL & REST)."""
from __future__ import annotations

import json
from typing import Any

from app.core.config import settings


def api_base(explicit: str | None = None) -> str:
    cfg = settings()
    if explicit:
        return explicit.rstrip("/")
    if cfg.public_base_url:
        return cfg.public_base_url.rstrip("/")
    return "http://localhost:8100"


def stream_base(base_url: str, subdomain: str, video_id: str) -> str:
    return f"{base_url.rstrip('/')}/media/t/{subdomain}/videos/{video_id}"


def serialize_video_row(
    row: Any,
    *,
    base_url: str,
    subdomain: str,
    frontend_url: str | None = None,
) -> dict[str, Any]:
    data = dict(row) if not isinstance(row, dict) else dict(row)
    video_id = str(data["id"])
    base = stream_base(base_url, subdomain, video_id)
    front = (frontend_url or settings().frontend_url or "http://localhost:4321").rstrip("/")
    renditions_raw = data.get("renditions") or []
    if isinstance(renditions_raw, str):
        try:
            renditions_raw = json.loads(renditions_raw)
        except ValueError:
            renditions_raw = []
    renditions: list[dict[str, Any]] = []
    for r in renditions_raw:
        if not isinstance(r, dict):
            continue
        playlist = str(r.get("playlist") or "")
        renditions.append(
            {
                "name": str(r.get("name") or ""),
                "height": int(r.get("height") or 0),
                "width": int(r.get("width") or 0),
                "bandwidth": int(r.get("bandwidth") or 0),
                "playlist_url": f"{base}/{playlist}" if playlist else "",
            }
        )
    status = str(data.get("status") or "processing")
    embed_url = f"{front}/embed/video/{video_id}"
    watch_url = f"{front}/videos/{video_id}"
    ready = status == "ready"
    has_thumb = bool(data.get("thumbnail_key"))
    return {
        "id": video_id,
        "class_id": str(data.get("class_id")),
        "subject_id": str(data["subject_id"]) if data.get("subject_id") else None,
        "teacher_id": str(data.get("teacher_id")),
        "title": str(data.get("title") or ""),
        "description": data.get("description"),
        "status": status,
        "error_message": data.get("error_message"),
        "original_filename": data.get("original_filename"),
        "source_mime": data.get("source_mime"),
        "size_bytes": int(data.get("size_bytes") or 0),
        "duration_seconds": float(data["duration_seconds"])
        if data.get("duration_seconds") is not None
        else None,
        "width": int(data["width"]) if data.get("width") is not None else None,
        "height": int(data["height"]) if data.get("height") is not None else None,
        "segment_seconds": int(data.get("segment_seconds") or settings().video_hls_segment_seconds),
        "segments_count": int(data.get("segments_count") or 0),
        "processing_ms": int(data["processing_ms"]) if data.get("processing_ms") is not None else None,
        "hls_url": f"{base}/master.m3u8" if ready else None,
        "master_playlist_url": f"{base}/master.m3u8" if ready else None,
        "mp4_url": f"{base}/source" if data.get("source_key") else None,
        "thumbnail_url": f"{base}/thumb.jpg" if has_thumb else None,
        "embed_url": embed_url,
        "watch_url": watch_url,
        "embed_code": (
            f'<iframe src="{embed_url}" width="960" height="540" '
            'frameborder="0" allowfullscreen loading="lazy" '
            'title="Video pembelajaran EduLink"></iframe>'
        ),
        "renditions": renditions,
        "created_at": data["created_at"].isoformat() if hasattr(data.get("created_at"), "isoformat") else str(data.get("created_at") or ""),
        "updated_at": data["updated_at"].isoformat() if hasattr(data.get("updated_at"), "isoformat") else str(data.get("updated_at") or ""),
    }


VIDEO_COLUMNS = (
    "id, school_id, class_id, subject_id, teacher_id, title, description, "
    "original_filename, source_mime, source_key, status, error_message, "
    "duration_seconds, width, height, size_bytes, hls_prefix, thumbnail_key, "
    "renditions, segments_count, segment_seconds, processing_ms, created_at, updated_at"
)
