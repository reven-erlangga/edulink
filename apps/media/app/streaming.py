"""Shared streaming helper with HTTP Range support for stored objects."""
from __future__ import annotations

from typing import Any

from flask import Response

from app.errors import ApiError
from app.storage import StorageError


def stream_stored_object(storage: Any, key: str, content_type: str, cache_control: str,
                         range_header: str | None = None) -> Response:
    try:
        obj = storage.get_object(key, range_header)
    except FileNotFoundError as exc:
        raise ApiError(404, "NOT_FOUND", "Objek tidak ditemukan") from exc
    except ValueError as exc:
        try:
            meta = storage.head(key)
            total = int(meta["size"]) if meta else 0
        except Exception:  # noqa: BLE001
            total = 0
        err = ApiError(416, "RANGE_NOT_SATISFIABLE", "Range tidak valid")
        err.headers = {"Content-Range": f"bytes */{total}"}  # type: ignore[attr-defined]
        raise err from exc
    except StorageError as exc:
        raise ApiError(503, "STORAGE_UNAVAILABLE", "Penyimpanan file sedang tidak tersedia") from exc
    except Exception as exc:  # noqa: BLE001
        raise ApiError(500, "INTERNAL_ERROR", "Gagal memproses media") from exc

    headers = {
        "Accept-Ranges": "bytes",
        "Cache-Control": cache_control,
        "Content-Length": str(obj["content_length"]),
    }
    if obj.get("content_range"):
        headers["Content-Range"] = str(obj["content_range"])
    if obj.get("etag"):
        headers["ETag"] = obj["etag"]
    status_code = 206 if obj.get("content_range") else 200

    def generate():
        for chunk in storage.iter_body(obj["body"]):
            yield chunk

    return Response(
        generate(),
        status=status_code,
        headers=headers,
        content_type=content_type,
    )
