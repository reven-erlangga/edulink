"""Pure video metadata, serialization, and HLS asset mapping helpers."""
from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Any

VIDEO_MIME_EXT = {
    "video/mp4": "mp4",
    "video/webm": "webm",
    "video/quicktime": "mov",
    "video/x-matroska": "mkv",
    "video/x-msvideo": "avi",
    "video/mpeg": "mpeg",
}
EXT_VIDEO_MIME = {
    "mp4": "video/mp4",
    "m4v": "video/mp4",
    "webm": "video/webm",
    "mov": "video/quicktime",
    "mkv": "video/x-matroska",
    "avi": "video/x-msvideo",
    "mpeg": "video/mpeg",
    "mpg": "video/mpeg",
}
ALLOWED_VIDEO_EXT = frozenset(EXT_VIDEO_MIME)
CONTENT_TYPES = {
    ".m3u8": "application/vnd.apple.mpegurl",
    ".ts": "video/mp2t",
    ".m4s": "video/iso.segment",
    ".mp4": "video/mp4",
    ".jpg": "image/jpeg",
    ".jpeg": "image/jpeg",
    ".png": "image/png",
}
SAFE_ASSET_RE = re.compile(r"^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$")


def video_content_type(filename: str, provided_mime: str | None) -> tuple[str, str] | None:
    ext = Path(filename or "").suffix.lower().lstrip(".")
    mime = (provided_mime or "").split(";")[0].strip().lower()
    if mime not in VIDEO_MIME_EXT or mime == "application/octet-stream":
        if ext in ALLOWED_VIDEO_EXT:
            mime = EXT_VIDEO_MIME[ext]
        else:
            return None
    if ext not in ALLOWED_VIDEO_EXT:
        ext = VIDEO_MIME_EXT.get(mime, "")
        if ext not in ALLOWED_VIDEO_EXT:
            return None
    return EXT_VIDEO_MIME.get(ext, mime), ext


def sniff_video_bytes(head: bytes, ext: str) -> bool:
    if len(head) < 12:
        return False
    if head[4:8] == b"ftyp":
        return True
    if head[:4] == b"\x1a\x45\xdf\xa3":
        return True
    if head[:4] == b"RIFF" and head[8:12] == b"AVI ":
        return True
    if head[:4] == b"\x00\x00\x01\xba":
        return True
    return False


def parse_heights(raw: str | None) -> list[int]:
    out: list[int] = []
    for part in str(raw or "").split(","):
        part = part.strip().lower().replace("p", "")
        if part.isdigit() and int(part) >= 144:
            out.append(int(part))
    return sorted(set(out)) or [360, 720, 1080]


def pick_renditions(source_height: int, raw_heights: str | None = None) -> list[int]:
    heights = parse_heights(raw_heights)
    allowed = [h for h in heights if h <= source_height]
    if not allowed:
        even = max(144, source_height - (source_height % 2))
        allowed = [even]
    return allowed


def bitrate_for(height: int) -> tuple[int, int]:
    if height >= 1080:
        return 5000, 5350
    if height >= 720:
        return 2500, 2675
    if height >= 480:
        return 1400, 1500
    if height >= 360:
        return 800, 856
    return 450, 500


def _iso(value: Any) -> str:
    if value is None:
        return ""
    if hasattr(value, "isoformat"):
        return value.isoformat()
    return str(value)


def serialize_video_row(row: dict[str, Any], *, base_url: str, subdomain: str,
                        frontend_url: str = "http://localhost:4321") -> dict[str, Any]:
    video_id = str(row["id"])
    base = base_url.rstrip("/")
    stream = f"{base}/media/t/{subdomain}/videos/{video_id}"
    front = (frontend_url or "http://localhost:4321").rstrip("/")
    renditions_raw = row.get("renditions") or []
    if isinstance(renditions_raw, str):
        try:
            renditions_raw = json.loads(renditions_raw)
        except ValueError:
            renditions_raw = []
    renditions: list[dict[str, Any]] = []
    for item in renditions_raw:
        if not isinstance(item, dict):
            continue
        playlist = str(item.get("playlist") or "")
        renditions.append({
            "name": str(item.get("name") or ""),
            "height": int(item.get("height") or 0),
            "width": int(item.get("width") or 0),
            "bandwidth": int(item.get("bandwidth") or 0),
            "playlist_url": f"{stream}/{playlist}" if playlist else "",
        })
    status = str(row.get("status") or "processing")
    ready = status == "ready"
    has_thumb = bool(row.get("thumbnail_key"))
    embed_url = f"{front}/embed/video/{video_id}"
    watch_url = f"{front}/videos/{video_id}"
    duration = row.get("duration_seconds")
    width = row.get("width")
    height = row.get("height")
    processing_ms = row.get("processing_ms")
    return {
        "id": video_id,
        "class_id": str(row.get("class_id")),
        "subject_id": str(row["subject_id"]) if row.get("subject_id") else None,
        "teacher_id": str(row.get("teacher_id")),
        "school_id": str(row.get("school_id")),
        "title": str(row.get("title") or ""),
        "description": row.get("description"),
        "status": status,
        "error_message": row.get("error_message"),
        "original_filename": row.get("original_filename"),
        "source_mime": row.get("source_mime"),
        "size_bytes": int(row.get("size_bytes") or 0),
        "duration_seconds": float(duration) if duration is not None else None,
        "width": int(width) if width is not None else None,
        "height": int(height) if height is not None else None,
        "segment_seconds": int(row.get("segment_seconds") or 6),
        "segments_count": int(row.get("segments_count") or 0),
        "processing_ms": int(processing_ms) if processing_ms is not None else None,
        "hls_url": f"{stream}/master.m3u8" if ready else None,
        "master_playlist_url": f"{stream}/master.m3u8" if ready else None,
        "mp4_url": f"{stream}/source" if row.get("source_key") else None,
        "thumbnail_url": f"{stream}/thumb.jpg" if has_thumb else None,
        "embed_url": embed_url,
        "watch_url": watch_url,
        "embed_code": (
            f'<iframe src="{embed_url}" width="960" height="540" '
            'frameborder="0" allowfullscreen loading="lazy" '
            'title="Video pembelajaran EduLink"></iframe>'
        ),
        "renditions": renditions,
        "created_at": _iso(row.get("created_at")),
        "updated_at": _iso(row.get("updated_at")),
    }


def asset_key(row: dict[str, Any], asset: str) -> tuple[str, str]:
    """Map a public HLS asset path to storage key + content-type."""
    if asset in ("", "master.m3u8"):
        prefix = row.get("hls_prefix")
        if not prefix:
            raise FileNotFoundError("Playlist belum tersedia")
        return f"{prefix}/master.m3u8", "application/vnd.apple.mpegurl"
    if asset == "thumb.jpg":
        key = row.get("thumbnail_key")
        if not key:
            raise FileNotFoundError("Thumbnail belum tersedia")
        return str(key), "image/jpeg"
    if asset == "source":
        return str(row["source_key"]), str(row.get("source_mime") or "video/mp4")
    if ".." in asset or asset.startswith("/") or not SAFE_ASSET_RE.match(asset):
        raise ValueError("Aset tidak valid")
    prefix = row.get("hls_prefix")
    if not prefix:
        raise FileNotFoundError("Aset belum tersedia")
    ext = Path(asset).suffix.lower()
    ct = CONTENT_TYPES.get(ext, "application/octet-stream")
    return f"{prefix}/{asset}", ct
