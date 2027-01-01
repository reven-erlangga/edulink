"""Video upload, processing orchestration, serialization, and streaming info."""
from __future__ import annotations

import shutil
import tempfile
import threading
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from app.auth import AuthUser
from app.config import Config
from app.errors import (
    ApiError, bad_request, forbidden, not_found, payload_too_large, precondition,
    service_unavailable, validation,
)
from app.features.videos import domain as video_domain
from app.features.videos import processing as video_processing
from app.storage import StorageError


class VideoService:
    def __init__(self, repo: Any, storage: Any, cfg: Config, academic: Any | None = None,
                 platform: Any | None = None, processor: Any | None = None) -> None:
        self.repo = repo
        self.storage = storage
        self.cfg = cfg
        self.academic = academic
        self.platform = platform
        self.processor = processor or video_processing.process_and_update_video

    def now(self) -> datetime:
        return datetime.now(timezone.utc)

    def _platform_int(self, auth: AuthUser, school_id: str | None, key: str, default: int) -> int:
        if self.platform is not None:
            try:
                values = self.platform.get_config(auth.raw_token, school_id)
                raw = values.get(key)
                if raw is not None:
                    val = int(raw)
                    if val > 0:
                        return val
            except Exception:  # noqa: BLE001
                pass
        return int(default)

    def _platform_str(self, auth: AuthUser, school_id: str | None, key: str, default: str) -> str:
        if self.platform is not None:
            try:
                values = self.platform.get_config(auth.raw_token, school_id)
                raw = values.get(key)
                if raw is not None and str(raw).strip():
                    return str(raw)
            except Exception:  # noqa: BLE001
                pass
        return str(default)

    def _require_assessment_write(self, auth: AuthUser) -> None:
        if not auth.can_write_assessment():
            raise forbidden("Tidak boleh mengelola media pembelajaran")

    def _class_access(self, auth: AuthUser, class_id: str) -> dict[str, Any]:
        class_id = (class_id or "").strip()
        try:
            uuid.UUID(class_id)
        except Exception as exc:  # noqa: BLE001
            raise bad_request("classId tidak valid") from exc
        if self.academic is None:
            raise service_unavailable("Layanan akademik tidak tersedia")
        cls = self.academic.get_class(auth.raw_token, class_id)
        if not cls:
            raise not_found("Kelas tidak ditemukan / di luar scope")
        school_id = str(cls.get("school_id") or "")
        if school_id and not auth.can_access_school(school_id):
            raise not_found("Kelas tidak ditemukan / di luar scope")
        return cls

    def _validate_subject(self, auth: AuthUser, subject_id: str | None) -> str | None:
        if not subject_id:
            return None
        subject_id = subject_id.strip()
        try:
            uuid.UUID(subject_id)
        except Exception as exc:  # noqa: BLE001
            raise bad_request("subjectId tidak valid") from exc
        checker = getattr(self.academic, "subject_exists", None)
        if callable(checker):
            if not checker(auth.raw_token, subject_id):
                raise bad_request("subjectId tidak ditemukan di sekolah ini")
        return subject_id

    def _run_processing(self, video_id: str, source_key: str, hls_prefix: str,
                        segment_seconds: int, rendition_heights: str, wait: bool) -> None:
        args = (self.repo, self.storage, self.cfg, video_id, source_key, hls_prefix)
        kwargs = {"segment_seconds": segment_seconds, "rendition_heights": rendition_heights}
        if wait:
            self.processor(*args, **kwargs)
        else:
            thread = threading.Thread(target=self.processor, args=args, kwargs=kwargs, daemon=True)
            thread.start()

    def _read_upload(self, stream: Any, max_bytes: int, tmp_dir: str, ext: str) -> tuple[str, int, bytes]:
        tmp_path = f"{tmp_dir}/source.{ext}"
        total = 0
        head = b""
        with open(tmp_path, "wb") as fh:
            while True:
                chunk = stream.read(1024 * 1024)
                if not chunk:
                    break
                if isinstance(chunk, str):
                    chunk = chunk.encode()
                total += len(chunk)
                if total > max_bytes:
                    raise payload_too_large(f"Ukuran video maksimal {max_bytes // (1024 * 1024)} MB")
                if len(head) < 16:
                    head += chunk[:16 - len(head)]
                fh.write(chunk)
        return tmp_path, total, head

    def upload(self, auth: AuthUser, *, class_id: str, subject_id: str | None,
               title: str, description: str | None, file_storage: Any,
               base_url: str, wait: bool = False) -> tuple[dict[str, Any], int]:
        self._require_assessment_write(auth)
        cls = self._class_access(auth, class_id)
        school_id = str(cls.get("school_id") or "")
        subject = self._validate_subject(auth, subject_id)
        title_clean = (title or "").strip()
        if not title_clean:
            raise bad_request("Judul video wajib diisi")
        if len(title_clean) > 200:
            raise bad_request("Judul video maksimal 200 karakter")
        description_clean = (description or "").strip() or None
        if file_storage is None:
            raise bad_request("Field file video wajib diisi")
        raw_name = (getattr(file_storage, "filename", None) or "video.mp4")[:200].strip() or "video.mp4"
        safe_name = Path(raw_name).name
        detected = video_domain.video_content_type(raw_name, getattr(file_storage, "mimetype", None))
        if detected is None:
            raise bad_request("Tipe video tidak didukung (MP4, WebM, MOV, MKV, AVI, MPEG)")
        mime, ext = detected
        max_mb = self._platform_int(auth, school_id, "storage.video_max_upload_mb", self.cfg.video_max_upload_mb)
        segment_seconds = self._platform_int(auth, school_id, "video.hls_segment_seconds", self.cfg.video_hls_segment_seconds)
        segment_seconds = max(1, min(int(segment_seconds), 30))
        rendition_heights = self._platform_str(
            auth, school_id, "video.rendition_heights", self.cfg.video_rendition_heights,
        )

        video_id = str(uuid.uuid4())
        tmp_dir = tempfile.mkdtemp(prefix="edulink_media_upload_")
        source_key = f"videos/{auth.org_id}/{video_id}/source.{ext}"
        hls_prefix = f"videos/{auth.org_id}/{video_id}/hls"
        try:
            tmp_path, total, head = self._read_upload(
                getattr(file_storage, "stream", file_storage), max_mb * 1024 * 1024, tmp_dir, ext,
            )
            if total == 0:
                raise validation("File video kosong")
            if not video_domain.sniff_video_bytes(head, ext):
                raise bad_request("Isi file bukan video yang valid")
            try:
                self.storage.put_file(source_key, tmp_path, mime)
            except StorageError as exc:
                raise ApiError(503, "STORAGE_UNAVAILABLE", "Penyimpanan file sedang tidak tersedia") from exc
            except Exception as exc:  # noqa: BLE001
                raise ApiError(503, "STORAGE_UNAVAILABLE", "Penyimpanan file sedang tidak tersedia") from exc
        except Exception:
            shutil.rmtree(tmp_dir, ignore_errors=True)
            raise
        finally:
            shutil.rmtree(tmp_dir, ignore_errors=True)

        now = self.now()
        subdomain = (auth.tenant or self.cfg.subdomain or "demo").strip().lower() or "demo"
        row = {
            "id": video_id, "org_id": auth.org_id, "school_id": school_id, "class_id": class_id,
            "subject_id": subject, "teacher_id": auth.user_id, "subdomain": subdomain,
            "title": title_clean, "description": description_clean,
            "original_filename": safe_name, "source_mime": mime, "source_key": source_key,
            "status": "processing", "error_message": None, "duration_seconds": None,
            "width": None, "height": None, "size_bytes": total, "hls_prefix": hls_prefix,
            "thumbnail_key": None, "renditions": [], "segments_count": 0,
            "segment_seconds": segment_seconds, "processing_ms": None,
            "created_at": now, "updated_at": now,
        }
        try:
            self.repo.insert_video(row)
        except Exception as exc:  # noqa: BLE001
            try:
                self.storage.delete_prefix(f"videos/{auth.org_id}/{video_id}/")
            except Exception:  # noqa: BLE001
                pass
            if isinstance(exc, ApiError):
                raise
            raise ApiError(500, "INTERNAL_ERROR", "Video gagal disimpan") from exc

        self._run_processing(video_id, source_key, hls_prefix, segment_seconds, rendition_heights, wait)
        saved = self.repo.get_video(auth.org_id, video_id)
        if saved is None:
            raise ApiError(500, "INTERNAL_ERROR", "Video gagal disimpan")
        payload = self._serialize(saved, base_url)
        return payload, (200 if payload["status"] == "ready" else 202)

    def _serialize(self, row: dict[str, Any], base_url: str) -> dict[str, Any]:
        subdomain = str(row.get("subdomain") or self.cfg.subdomain or "demo")
        return video_domain.serialize_video_row(
            row, base_url=base_url, subdomain=subdomain, frontend_url=self.cfg.frontend_url,
        )

    def retry(self, auth: AuthUser, video_id: str, base_url: str,
              wait: bool = False) -> tuple[dict[str, Any], int]:
        self._require_assessment_write(auth)
        vid = self._parse_uuid(video_id, "video_id")
        row = self.repo.get_video(auth.org_id, vid)
        if row is None:
            raise not_found("Video tidak ditemukan")
        if not auth.can_access_school(row.get("school_id")):
            raise not_found("Video tidak ditemukan")
        hls_prefix = row.get("hls_prefix") or f"videos/{auth.org_id}/{vid}/hls"
        segment_seconds = int(row.get("segment_seconds") or self.cfg.video_hls_segment_seconds)
        rendition_heights = self._platform_str(
            auth, row.get("school_id"), "video.rendition_heights", self.cfg.video_rendition_heights,
        )
        self.repo.update_status(vid, "processing", None)
        self._run_processing(vid, str(row["source_key"]), hls_prefix, segment_seconds, rendition_heights, wait)
        saved = self.repo.get_video(auth.org_id, vid)
        if saved is None:
            raise not_found("Video tidak ditemukan")
        payload = self._serialize(saved, base_url)
        return payload, (200 if payload["status"] == "ready" else 202)

    def _parse_uuid(self, raw: str, field: str) -> str:
        try:
            return str(uuid.UUID((raw or "").strip()))
        except Exception as exc:  # noqa: BLE001
            raise not_found("Video tidak ditemukan") from exc

    def get_video(self, auth: AuthUser, video_id: str, base_url: str) -> dict[str, Any]:
        vid = self._parse_uuid(video_id, "video_id")
        row = self.repo.get_video(auth.org_id, vid)
        if row is None or not auth.can_access_school(row.get("school_id")):
            raise not_found("Video tidak ditemukan")
        return self._serialize(row, base_url)

    def list_videos(self, auth: AuthUser, class_id: str | None, base_url: str) -> list[dict[str, Any]]:
        rows = self.repo.list_videos(auth.org_id, (class_id or "").strip() or None)
        return [self._serialize(r, base_url) for r in rows if auth.can_access_school(r.get("school_id"))]

    def update_video(self, auth: AuthUser, video_id: str, body: dict[str, Any], base_url: str) -> dict[str, Any]:
        self._require_assessment_write(auth)
        if not isinstance(body, dict):
            raise validation("body JSON tidak valid")
        title = None
        if "title" in body and body.get("title") is not None:
            title = str(body["title"]).strip()
            if not title:
                raise validation("Judul video wajib diisi")
            if len(title) > 200:
                raise validation("Judul video maksimal 200 karakter")
        description = None
        if "description" in body:
            description = str(body.get("description") or "").strip()
        if title is None and "description" not in body:
            raise validation("Tidak ada perubahan")
        row = self.repo.update_meta(auth.org_id, self._parse_uuid(video_id, "video_id"), title, description)
        if row is None or not auth.can_access_school(row.get("school_id")):
            raise not_found("Video tidak ditemukan")
        return self._serialize(row, base_url)

    def delete_video(self, auth: AuthUser, video_id: str) -> bool:
        self._require_assessment_write(auth)
        vid = self._parse_uuid(video_id, "video_id")
        row = self.repo.get_video(auth.org_id, vid)
        if row is None or not auth.can_access_school(row.get("school_id")):
            raise not_found("Video tidak ditemukan")
        if not self.repo.delete_video(auth.org_id, vid):
            raise not_found("Video tidak ditemukan")
        try:
            self.storage.delete_prefix(f"videos/{auth.org_id}/{vid}/")
        except Exception:  # noqa: BLE001
            pass
        return True

    # ── public streaming ────────────────────────────────────────────────────
    def _public_row(self, subdomain: str, video_id: str) -> dict[str, Any]:
        vid = self._parse_uuid(video_id, "video_id")
        row = self.repo.get_public_video(subdomain.lower(), vid)
        if row is None:
            raise not_found("Video tidak ditemukan")
        return row

    def meta(self, subdomain: str, video_id: str, base_url: str) -> dict[str, Any]:
        row = self._public_row(subdomain, video_id)
        payload = self._serialize(row, base_url)
        return {
            "id": payload["id"], "title": payload["title"],
            "description": payload["description"], "status": payload["status"],
            "duration_seconds": payload["duration_seconds"], "width": payload["width"],
            "height": payload["height"], "segments_count": payload["segments_count"],
            "segment_seconds": payload["segment_seconds"], "renditions": payload["renditions"],
            "thumbnail_url": payload["thumbnail_url"], "hls_url": payload["hls_url"],
        }

    def stream_asset(self, subdomain: str, video_id: str, asset: str) -> dict[str, Any]:
        row = self._public_row(subdomain, video_id)
        asset = (asset or "").strip()
        if asset not in ("", "master.m3u8", "thumb.jpg", "source") and row.get("status") != "ready":
            raise ApiError(409, "VIDEO_PROCESSING", "Video masih diproses")
        try:
            key, content_type = video_domain.asset_key(row, asset)
        except FileNotFoundError as exc:
            raise not_found(str(exc)) from exc
        except ValueError as exc:
            raise not_found("Aset tidak valid") from exc
        cache = (
            "public, max-age=31536000, immutable"
            if asset.endswith((".ts", ".m4s", ".jpg"))
            else "public, max-age=60"
        )
        return {"key": key, "content_type": content_type, "cache_control": cache}
