"""Pure upload validation helpers mirrored from backend/app/main.py + media.py."""
from __future__ import annotations

import base64
import re
from pathlib import Path

from app.errors import bad_request, payload_too_large, validation

IMAGE_DATA_URL_RE = re.compile(r"^data:image/(png|jpeg|jpg|webp);base64,(.+)$", re.S)
ANY_DATA_URL_RE = re.compile(r"^data:([a-zA-Z0-9.+/-]+);base64,(.+)$", re.S)
SAFE_KEY_RE = re.compile(r"^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$")
PUBLIC_KEY_PREFIXES = ("avatars/", "chat/", "materials/", "logos/", "attendance/")

MATERIAL_TYPES: dict[str, tuple[str, str]] = {
    "pdf": ("pdf", "application/pdf"),
    "png": ("png", "image/png"),
    "jpg": ("jpg", "image/jpeg"),
    "jpeg": ("jpg", "image/jpeg"),
    "webp": ("webp", "image/webp"),
    "gif": ("gif", "image/gif"),
    "doc": ("doc", "application/msword"),
    "docx": ("docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"),
    "xls": ("xls", "application/vnd.ms-excel"),
    "xlsx": ("xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"),
    "ppt": ("ppt", "application/vnd.ms-powerpoint"),
    "pptx": ("pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"),
    "zip": ("zip", "application/zip"),
    "txt": ("txt", "text/plain"),
    "csv": ("csv", "text/csv"),
}
MATERIAL_MAGIC: dict[str, bytes] = {
    "pdf": b"%PDF",
    "png": b"\x89PNG\r\n\x1a\n",
    "jpg": b"\xff\xd8\xff",
    "gif": b"GIF8",
    "zip": b"PK\x03\x04",
    "doc": b"\xd0\xcf\x11\xe0",
    "xls": b"\xd0\xcf\x11\xe0",
    "ppt": b"\xd0\xcf\x11\xe0",
}
MATERIAL_MAGIC_ALIAS = {"docx": "zip", "xlsx": "zip", "pptx": "zip", "jpeg": "jpg"}


def sanitize_name(raw: str | None, default: str = "lampiran", max_len: int = 180) -> str:
    name = (raw or default)[:max_len].strip() or default
    cleaned = re.sub(r"[^A-Za-z0-9._ -]", "_", name).strip()
    return cleaned or default


def detect_image_bytes(raw: bytes) -> tuple[str, str] | None:
    if raw.startswith(b"\x89PNG\r\n\x1a\n"):
        return "png", "image/png"
    if raw.startswith(b"\xff\xd8\xff"):
        return "jpg", "image/jpeg"
    if len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP":
        return "webp", "image/webp"
    return None


def decode_image_data_url(data_url: str, max_bytes: int, limit_label: str = "1,5 MB") -> tuple[str, str, bytes]:
    m = IMAGE_DATA_URL_RE.match(str(data_url or ""))
    if not m:
        raise validation("Format gambar harus PNG/JPEG/WebP")
    try:
        raw = base64.b64decode(m.group(2), validate=True)
    except Exception as exc:  # noqa: BLE001
        raise validation("Data gambar rusak") from exc
    if not raw:
        raise payload_too_large(f"Ukuran gambar maksimal {limit_label}")
    if len(raw) > max_bytes:
        raise payload_too_large(f"Ukuran gambar maksimal {limit_label}")
    detected = detect_image_bytes(raw)
    if detected is None:
        raise validation("Isi file bukan gambar PNG/JPEG/WebP yang valid")
    ext, mime = detected
    return ext, mime, raw


def decode_any_data_url(data_url: str) -> tuple[str, bytes]:
    m = ANY_DATA_URL_RE.match(str(data_url or ""))
    if not m:
        raise validation("Format file tidak valid")
    try:
        raw = base64.b64decode(m.group(2), validate=True)
    except Exception as exc:  # noqa: BLE001
        raise validation("Data file rusak") from exc
    return m.group(1).lower(), raw


def validate_chat_file(mime: str, raw: bytes) -> str | None:
    if mime == "image/png" and raw.startswith(b"\x89PNG\r\n\x1a\n"):
        return "png"
    if mime == "image/jpeg" and raw.startswith(b"\xff\xd8\xff"):
        return "jpg"
    if mime == "image/webp" and len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP":
        return "webp"
    if mime == "image/gif" and raw[:6] in (b"GIF87a", b"GIF89a"):
        return "gif"
    if mime == "application/pdf" and raw.startswith(b"%PDF"):
        return "pdf"
    if mime in {
        "application/zip",
        "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        "application/vnd.openxmlformats-officedocument.presentationml.presentation",
    } and raw[:4] == b"PK\x03\x04":
        if mime == "application/zip":
            return "zip"
        if "word" in mime:
            return "docx"
        if "spreadsheet" in mime:
            return "xlsx"
        return "pptx"
    if mime in {"text/plain", "text/csv"}:
        if b"\x00" in raw[:4096]:
            return None
        return "txt"
    if mime == "application/msword" and raw.startswith(b"\xd0\xcf\x11\xe0"):
        return "doc"
    return None


def validate_material(raw: bytes, filename: str, provided_mime: str | None) -> tuple[str, str, str]:
    ext = Path(filename or "").suffix.lower().lstrip(".")
    mime = (provided_mime or "").split(";")[0].strip().lower()
    if ext not in MATERIAL_TYPES:
        reverse = {v[1]: k for k, v in MATERIAL_TYPES.items()}
        ext = reverse.get(mime, "")
    if ext not in MATERIAL_TYPES:
        raise bad_request("Tipe file materi tidak didukung (PDF, Office, gambar, ZIP, TXT/CSV)")
    canonical_ext, canonical_mime = MATERIAL_TYPES[ext]
    magic_key = MATERIAL_MAGIC_ALIAS.get(ext, ext)
    if magic_key in MATERIAL_MAGIC and not raw.startswith(MATERIAL_MAGIC[magic_key]):
        if not (ext == "webp" and len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP"):
            raise bad_request("Isi file tidak sesuai tipe materi")
    if ext == "webp" and not (len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP"):
        raise bad_request("Isi file bukan WebP valid")
    if ext in ("txt", "csv") and b"\x00" in raw[:4096]:
        raise bad_request("Isi file teks tidak valid")
    return canonical_ext, canonical_mime, mime or canonical_mime


def is_public_key(key: str) -> bool:
    if not key or ".." in key or not SAFE_KEY_RE.match(key):
        return False
    return key.startswith(PUBLIC_KEY_PREFIXES)
