"""Upload application service: avatar, logo, chat, attendance, material."""
from __future__ import annotations

import uuid
from typing import Any

from app.auth import AuthUser
from app.config import Config
from app.errors import ApiError, bad_request, forbidden, not_found, payload_too_large, validation
from app.features.uploads import domain as upload_domain
from app.storage import StorageError


class UploadService:
    def __init__(self, storage: Any, cfg: Config, platform: Any | None = None) -> None:
        self.storage = storage
        self.cfg = cfg
        self.platform = platform

    def _object_url(self, base_url: str, key: str) -> str:
        base = (self.cfg.public_base_url or base_url or "").rstrip("/")
        return f"{base}/media/object/{key}"

    def _store(self, key: str, raw: bytes, mime: str, cache_control: str = "public, max-age=86400") -> None:
        try:
            self.storage.put_bytes(key, raw, mime, cache_control)
        except StorageError as exc:
            raise ApiError(503, "STORAGE_UNAVAILABLE", "Penyimpanan file sedang tidak tersedia") from exc
        except Exception as exc:  # noqa: BLE001
            raise ApiError(503, "STORAGE_UNAVAILABLE", "Penyimpanan file sedang tidak tersedia") from exc

    def _upload_image_file(self, auth: AuthUser, body: dict[str, Any], base_url: str,
                           prefix: str, max_bytes: int, limit_label: str) -> dict[str, Any]:
        if not isinstance(body, dict):
            raise validation("Body JSON tidak valid")
        ext, mime, raw = upload_domain.decode_image_data_url(str(body.get("dataUrl") or ""), max_bytes, limit_label)
        key = f"{prefix}/{uuid.uuid4().hex}.{ext}"
        self._store(key, raw, mime)
        return {"url": self._object_url(base_url, key), "key": key}

    def upload_avatar(self, auth: AuthUser, body: dict[str, Any], base_url: str) -> dict[str, Any]:
        return self._upload_image_file(
            auth, body, base_url, "avatars", self.cfg.avatar_max_bytes, "1,5 MB",
        )

    def upload_logo(self, auth: AuthUser, body: dict[str, Any], base_url: str) -> dict[str, Any]:
        return self._upload_image_file(
            auth, body, base_url, "logos", self.cfg.avatar_max_bytes, "1,5 MB",
        )

    def upload_chat(self, auth: AuthUser, body: dict[str, Any], base_url: str) -> dict[str, Any]:
        if not isinstance(body, dict):
            raise validation("Body JSON tidak valid")
        mime, raw = upload_domain.decode_any_data_url(str(body.get("dataUrl") or ""))
        if not raw:
            raise payload_too_large("Ukuran file maksimal 5 MB")
        if len(raw) > self.cfg.chat_max_bytes:
            raise payload_too_large("Ukuran file maksimal 5 MB")
        ext = upload_domain.validate_chat_file(mime, raw)
        if not ext:
            raise validation("Tipe file tidak didukung (gambar/PDF/Office/ZIP/TXT)")
        safe_name = upload_domain.sanitize_name(str(body.get("name") or "lampiran"), "lampiran")
        key = f"chat/{uuid.uuid4().hex}.{ext}"
        self._store(key, raw, mime)
        return {
            "url": self._object_url(base_url, key), "key": key, "name": safe_name,
            "mime": mime, "size": len(raw),
        }

    def upload_attendance(self, auth: AuthUser, body: dict[str, Any], base_url: str) -> dict[str, Any]:
        if not auth.can_write_attendance():
            raise forbidden("Akses ditolak — Anda tidak memiliki izin ini")
        if not isinstance(body, dict):
            raise validation("Body JSON tidak valid")
        ext, mime, raw = upload_domain.decode_image_data_url(
            str(body.get("dataUrl") or ""), self.cfg.attendance_max_bytes, "5 MB",
        )
        safe_name = upload_domain.sanitize_name(str(body.get("name") or "bukti-presensi"), "bukti-presensi")
        key = f"attendance/{uuid.uuid4().hex}.{ext}"
        self._store(key, raw, mime)
        return {
            "url": self._object_url(base_url, key), "key": key, "name": safe_name,
            "mime": mime, "size": len(raw),
        }

    def _material_max_mb(self, auth: AuthUser) -> int:
        if self.platform is not None:
            try:
                config = self.platform.get_config(auth.raw_token, None)
                value = config.get("storage.material_max_upload_mb")
                if value is not None:
                    parsed = int(value)
                    if parsed > 0:
                        return parsed
            except Exception:  # noqa: BLE001
                pass
        return int(self.cfg.material_max_upload_mb)

    def upload_material(self, auth: AuthUser, file_storage: Any, base_url: str) -> dict[str, Any]:
        if not auth.can_write_assessment():
            raise forbidden("Akses ditolak — Anda tidak memiliki izin ini")
        if file_storage is None:
            raise bad_request("Field file wajib diisi")
        raw_name = (getattr(file_storage, "filename", None) or "materi")[:180].strip() or "materi"
        safe_name = upload_domain.sanitize_name(raw_name, "materi")
        raw = file_storage.read()
        if not raw:
            raise validation("File kosong")
        max_mb = self._material_max_mb(auth)
        if len(raw) > max_mb * 1024 * 1024:
            raise payload_too_large(f"Ukuran file materi maksimal {max_mb} MB")
        ext, mime, _ = upload_domain.validate_material(raw, raw_name, getattr(file_storage, "mimetype", None))
        key = f"materials/{uuid.uuid4().hex}.{ext}"
        self._store(key, raw, mime)
        return {
            "key": key, "url": self._object_url(base_url, key), "name": safe_name,
            "mime": mime, "size": len(raw),
        }

    def object_meta(self, key: str) -> dict[str, Any]:
        if not upload_domain.is_public_key(key):
            raise not_found("Objek tidak ditemukan")
        try:
            meta = self.storage.head(key)
        except StorageError as exc:
            raise ApiError(503, "STORAGE_UNAVAILABLE", "Penyimpanan file sedang tidak tersedia") from exc
        except Exception as exc:  # noqa: BLE001
            raise ApiError(503, "STORAGE_UNAVAILABLE", "Penyimpanan file sedang tidak tersedia") from exc
        if meta is None:
            raise not_found("Objek tidak ditemukan")
        return meta
