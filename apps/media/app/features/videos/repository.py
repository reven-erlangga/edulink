"""Video repository port and in-memory adapter."""
from __future__ import annotations

import copy
import threading
import uuid
from datetime import datetime, timezone
from typing import Any, Protocol


class VideoRepository(Protocol):
    def ping(self) -> None: ...
    def insert_video(self, row: dict[str, Any]) -> None: ...
    def get_video(self, org_id: str, video_id: str) -> dict[str, Any] | None: ...
    def get_public_video(self, subdomain: str, video_id: str) -> dict[str, Any] | None: ...
    def list_videos(self, org_id: str, class_id: str | None = None) -> list[dict[str, Any]]: ...
    def update_status(self, video_id: str, status: str, error_message: str | None = None) -> None: ...
    def update_ready(self, video_id: str, manifest: dict[str, Any]) -> None: ...
    def update_meta(self, org_id: str, video_id: str, title: str | None,
                    description: str | None) -> dict[str, Any] | None: ...
    def delete_video(self, org_id: str, video_id: str) -> bool: ...


class MemoryVideoRepository:
    def __init__(self) -> None:
        self._lock = threading.RLock()
        self.videos: dict[str, dict[str, Any]] = {}

    def ping(self) -> None:
        return None

    def insert_video(self, row: dict[str, Any]) -> None:
        with self._lock:
            if row["id"] in self.videos:
                raise ValueError("video id already exists")
            self.videos[row["id"]] = copy.deepcopy(row)

    def get_video(self, org_id: str, video_id: str) -> dict[str, Any] | None:
        with self._lock:
            row = self.videos.get(video_id)
            if not row or row.get("org_id") != org_id:
                return None
            return copy.deepcopy(row)

    def get_public_video(self, subdomain: str, video_id: str) -> dict[str, Any] | None:
        with self._lock:
            row = self.videos.get(video_id)
            if not row:
                return None
            if subdomain and str(row.get("subdomain") or "") != subdomain:
                return None
            return copy.deepcopy(row)

    def list_videos(self, org_id: str, class_id: str | None = None) -> list[dict[str, Any]]:
        with self._lock:
            rows = [
                copy.deepcopy(r) for r in self.videos.values()
                if r.get("org_id") == org_id and (not class_id or r.get("class_id") == class_id)
            ]
        rows.sort(key=lambda r: (str(r.get("created_at") or ""), str(r.get("id") or "")), reverse=True)
        return rows[:100]

    def update_status(self, video_id: str, status: str, error_message: str | None = None) -> None:
        with self._lock:
            row = self.videos.get(video_id)
            if row:
                row["status"] = status
                row["error_message"] = error_message
                row["updated_at"] = datetime.now(timezone.utc)

    def update_ready(self, video_id: str, manifest: dict[str, Any]) -> None:
        with self._lock:
            row = self.videos.get(video_id)
            if not row:
                return
            row.update({
                "status": "ready",
                "error_message": None,
                "duration_seconds": manifest.get("duration_seconds"),
                "width": manifest.get("width"),
                "height": manifest.get("height"),
                "renditions": manifest.get("renditions") or [],
                "segments_count": manifest.get("segments_count") or 0,
                "segment_seconds": manifest.get("segment_seconds") or 6,
                "hls_prefix": manifest.get("hls_prefix") or row.get("hls_prefix"),
                "thumbnail_key": manifest.get("thumbnail_key"),
                "processing_ms": manifest.get("processing_ms"),
                "updated_at": datetime.now(timezone.utc),
            })

    def update_meta(self, org_id: str, video_id: str, title: str | None,
                    description: str | None) -> dict[str, Any] | None:
        with self._lock:
            row = self.videos.get(video_id)
            if not row or row.get("org_id") != org_id:
                return None
            if title is not None:
                row["title"] = title
            if description is not None:
                row["description"] = description
            row["updated_at"] = datetime.now(timezone.utc)
            return copy.deepcopy(row)

    def delete_video(self, org_id: str, video_id: str) -> bool:
        with self._lock:
            row = self.videos.get(video_id)
            if not row or row.get("org_id") != org_id:
                return False
            self.videos.pop(video_id, None)
            return True
