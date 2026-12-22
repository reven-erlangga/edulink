"""Endpoint media: upload materi/video, retry processing, streaming HLS + objek MinIO.

- Upload avatar/chat tetap di `main.py` (kini menulis ke MinIO).
- `/uploads/material`  → file materi ke MinIO (URL stabil lewat `/media/object/...`).
- `/videos`            → upload video ke MinIO + transcode HLS tersegmentasi.
- `/media/t/{subdomain}/videos/{id}/...` → streaming HLS/master/segmen/thumb/source.
- `/media/object/{key}` → proxy objek MinIO (avatar, chat, lampiran materi).
"""
from __future__ import annotations

import mimetypes
import re
import shutil
import tempfile
import uuid
from pathlib import Path

import structlog
from fastapi import APIRouter, BackgroundTasks, HTTPException, Query, Request
from fastapi.responses import JSONResponse, StreamingResponse
from sqlalchemy import text as sa_text
from starlette.concurrency import iterate_in_threadpool, run_in_threadpool
from starlette.datastructures import UploadFile

from app.core.config import settings
from app.core.permissions import Permission
from app.db.tenant_router import TenantInactiveError, TenantNotFoundError
from app.db.tenant_router import router as tenant_router
from app.domains.tenant.services.scope import pinned_session
from app.domains.tenant.services.videos import (
    VIDEO_COLUMNS,
    serialize_video_row,
)
from app.services.storage import StorageError, get_storage
from app.services.video_processing import (
    process_and_update_video,
    sniff_video_bytes,
    video_content_type,
)

logger = structlog.get_logger()
router = APIRouter()

_SAFE_ASSET = re.compile(r"^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$")
_SAFE_KEY = re.compile(r"^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$")
_PUBLIC_KEY_PREFIXES = ("avatars/", "chat/", "materials/", "logos/")

_MATERIAL_TYPES: dict[str, tuple[str, str]] = {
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
_MATERIAL_MAGIC: dict[str, str] = {
    "pdf": b"%PDF",
    "png": b"\x89PNG\r\n\x1a\n",
    "jpg": b"\xff\xd8\xff",
    "gif": b"GIF8",
    "zip": b"PK\x03\x04",
    "doc": b"\xd0\xcf\x11\xe0",
    "xls": b"\xd0\xcf\x11\xe0",
    "ppt": b"\xd0\xcf\x11\xe0",
}
_MATERIAL_MAGIC_ALIAS = {"docx": "zip", "xlsx": "zip", "pptx": "zip", "jpeg": "jpg"}


# ── helpers ──────────────────────────────────────────────────────────────────
def _http_from_gql(exc: Exception) -> HTTPException:
    code = (getattr(exc, "extensions", None) or {}).get("code")
    status = {
        "UNAUTHENTICATED": 401,
        "TOKEN_INVALID": 401,
        "TOKEN_EXPIRED": 401,
        "TENANT_MISMATCH": 401,
        "TENANT_NOT_FOUND": 404,
        "TENANT_SUSPENDED": 403,
        "PERMISSION_DENIED": 403,
        "NOT_FOUND": 404,
        "BAD_REQUEST": 400,
        "PRECONDITION_FAILED": 412,
    }.get(code or "", 500)
    detail = str(exc)
    if code == "PERMISSION_DENIED":
        detail = "Akses ditolak — Anda tidak memiliki izin ini"
    return HTTPException(status_code=status, detail=detail)


async def _ctx_access(request: Request):
    from app.api.graphql.tenant import TenantContext

    ctx = TenantContext(request)
    try:
        access = await ctx.authenticate()
    except Exception as exc:  # noqa: BLE001
        raise _http_from_gql(exc) from exc
    return ctx, access


def _require(access, permission: str) -> None:
    from app.api.graphql.guards import require_permission

    try:
        require_permission(access, permission)
    except Exception as exc:  # noqa: BLE001
        raise _http_from_gql(exc) from exc


async def _cfg_int(ctx, access, school_id, key: str, default: int) -> int:
    """Resolve ambang dari config engine; fallback default env bila key belum ada."""
    try:
        from app.services.config import ConfigContext, make_service
        from app.services.config_repo import SqlConfigRepo

        svc = make_service(SqlConfigRepo(ctx.db))
        c = ConfigContext(
            organization_id=str(access.organization_id),
            school_id=str(school_id) if school_id else None,
        )
        return int(await svc.resolve(c, key))
    except Exception:  # noqa: BLE001
        return int(default)


async def _cfg_str(ctx, access, school_id, key: str, default: str) -> str:
    try:
        from app.services.config import ConfigContext, make_service
        from app.services.config_repo import SqlConfigRepo

        svc = make_service(SqlConfigRepo(ctx.db))
        c = ConfigContext(
            organization_id=str(access.organization_id),
            school_id=str(school_id) if school_id else None,
        )
        return str(await svc.resolve(c, key))
    except Exception:  # noqa: BLE001
        return default


def _base_url(request: Request) -> str:
    cfg = settings()
    if cfg.public_base_url:
        return cfg.public_base_url.rstrip("/")
    return str(request.base_url).rstrip("/")


async def _subdomain(access) -> str:
    try:
        row = await tenant_router.catalog.get_by_id(access.organization_id)
        return row.subdomain
    except Exception:  # noqa: BLE001
        return "demo"


def _parse_uuid(value: str | None, field: str, required: bool = False) -> uuid.UUID | None:
    raw = (value or "").strip()
    if not raw:
        if required:
            raise HTTPException(status_code=400, detail=f"{field} wajib diisi")
        return None
    try:
        return uuid.UUID(raw)
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=f"{field} tidak valid") from exc


async def _load_video(ctx, access, video_id: uuid.UUID):
    async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
        row = (
            await conn.execute(
                sa_text(f"SELECT {VIDEO_COLUMNS} FROM learning_videos WHERE id = :id"),
                {"id": str(video_id)},
            )
        ).mappings().first()
    return dict(row) if row else None


async def _serialize_for(ctx, access, row) -> dict:
    return serialize_video_row(
        row,
        base_url=_base_url(ctx.request),
        subdomain=await _subdomain(access),
    )


def _media_error(exc: Exception) -> HTTPException:
    if isinstance(exc, FileNotFoundError):
        return HTTPException(status_code=404, detail="Objek tidak ditemukan")
    if isinstance(exc, StorageError):
        return HTTPException(status_code=503, detail="Penyimpanan file sedang tidak tersedia")
    return HTTPException(status_code=500, detail="Gagal memproses media")


# ── upload materi ────────────────────────────────────────────────────────────
def _validate_material(raw: bytes, filename: str, provided_mime: str | None) -> tuple[str, str, str]:
    ext = Path(filename or "").suffix.lower().lstrip(".")
    mime = (provided_mime or "").split(";")[0].strip().lower()
    if ext not in _MATERIAL_TYPES:
        # fallback dari MIME
        rev = {v[1]: k for k, v in _MATERIAL_TYPES.items()}
        ext = rev.get(mime, "")
    if ext not in _MATERIAL_TYPES:
        raise HTTPException(
            status_code=400,
            detail="Tipe file materi tidak didukung (PDF, Office, gambar, ZIP, TXT/CSV)",
        )
    canonical_ext, canonical_mime = _MATERIAL_TYPES[ext]
    magic_key = _MATERIAL_MAGIC_ALIAS.get(ext, ext)
    if magic_key in _MATERIAL_MAGIC and not raw.startswith(_MATERIAL_MAGIC[magic_key]):
        # webp butuh pengecekan RIFF....WEBP
        if not (
            ext == "webp"
            and len(raw) > 12
            and raw[:4] == b"RIFF"
            and raw[8:12] == b"WEBP"
        ):
            raise HTTPException(status_code=400, detail="Isi file tidak sesuai tipe materi")
    if ext == "webp" and not (len(raw) > 12 and raw[:4] == b"RIFF" and raw[8:12] == b"WEBP"):
        raise HTTPException(status_code=400, detail="Isi file bukan WebP valid")
    if ext in ("txt", "csv") and b"\x00" in raw[:4096]:
        raise HTTPException(status_code=400, detail="Isi file teks tidak valid")
    return canonical_ext, canonical_mime, mime or canonical_mime


@router.post("/uploads/material")
async def upload_material(request: Request) -> dict:
    """Upload lampiran materi (PDF/Office/gambar/ZIP/TXT) → MinIO."""
    ctx, access = await _ctx_access(request)
    _require(access, Permission.ASSESSMENT_WRITE)
    ctype = (request.headers.get("content-type") or "").lower()
    if "multipart/form-data" not in ctype:
        raise HTTPException(status_code=400, detail="Gunakan multipart/form-data")
    try:
        form = await request.form()
    except Exception as exc:  # noqa: BLE001
        raise HTTPException(status_code=400, detail="Body multipart tidak valid") from exc
    upload = form.get("file")
    if upload is None or isinstance(upload, str):
        raise HTTPException(status_code=400, detail="Field file wajib diisi")
    assert isinstance(upload, UploadFile)
    raw_name = (upload.filename or "materi")[:180].strip() or "materi"
    safe_name = re.sub(r"[^A-Za-z0-9._ -]", "_", raw_name).strip() or "materi"
    max_mb = await _cfg_int(
        ctx, access, None, "storage.material_max_upload_mb", settings().material_max_upload_mb
    )
    raw = await upload.read()
    await upload.close()
    if not raw:
        raise HTTPException(status_code=400, detail="File kosong")
    if len(raw) > max_mb * 1024 * 1024:
        raise HTTPException(status_code=413, detail=f"Ukuran file materi maksimal {max_mb} MB")
    ext, mime, _ = _validate_material(raw, raw_name, upload.content_type)
    stored = f"{uuid.uuid4().hex}.{ext}"
    key = f"materials/{stored}"
    try:
        await run_in_threadpool(get_storage().put_bytes, key, raw, mime, "public, max-age=86400")
    except Exception as exc:  # noqa: BLE001
        raise _media_error(exc) from exc
    base = _base_url(request)
    return {
        "key": key,
        "url": f"{base}/media/object/{key}",
        "name": safe_name,
        "mime": mime,
        "size": len(raw),
    }


# ── upload / retry video ─────────────────────────────────────────────────────
@router.post("/videos")
async def upload_video(
    request: Request,
    background_tasks: BackgroundTasks,
    wait: bool = Query(False),
) -> JSONResponse:
    """Upload video pembelajaran → MinIO → transcode HLS tersegmentasi (background)."""
    ctx, access = await _ctx_access(request)
    _require(access, Permission.ASSESSMENT_WRITE)
    ctype = (request.headers.get("content-type") or "").lower()
    if "multipart/form-data" not in ctype:
        raise HTTPException(status_code=400, detail="Gunakan multipart/form-data")
    try:
        form = await request.form()
    except Exception as exc:  # noqa: BLE001
        raise HTTPException(status_code=400, detail="Body multipart tidak valid") from exc

    class_id = _parse_uuid(
        str(form.get("classId") or form.get("class_id") or ""), "classId", required=True
    )
    subject_id = _parse_uuid(
        str(form.get("subjectId") or form.get("subject_id") or ""), "subjectId"
    )
    title = str(form.get("title") or "").strip()
    description = str(form.get("description") or "").strip() or None
    upload = form.get("file") or form.get("video")
    if not title:
        raise HTTPException(status_code=400, detail="Judul video wajib diisi")
    if len(title) > 200:
        raise HTTPException(status_code=400, detail="Judul video maksimal 200 karakter")
    if upload is None or isinstance(upload, str):
        raise HTTPException(status_code=400, detail="Field file video wajib diisi")
    assert isinstance(upload, UploadFile)
    raw_name = (upload.filename or "video.mp4")[:200].strip() or "video.mp4"
    safe_name = re.sub(r"[^A-Za-z0-9._ -]", "_", raw_name).strip() or "video.mp4"
    detected = video_content_type(raw_name, upload.content_type)
    if detected is None:
        await upload.close()
        raise HTTPException(
            status_code=400,
            detail="Tipe video tidak didukung (MP4, WebM, MOV, MKV, AVI, MPEG)",
        )
    mime, ext = detected

    # Validasi kelas + sekolah dalam scope (RLS + guru pengampu/org admin).
    from app.api.graphql.tenant import _att_class_access

    try:
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cls = await _att_class_access(conn, access, str(class_id))
            if subject_id is not None:
                sub = (
                    await conn.execute(
                        sa_text("SELECT id FROM subjects WHERE id = :s AND school_id = :sc"),
                        {"s": str(subject_id), "sc": str(cls["school_id"])},
                    )
                ).first()
                if sub is None:
                    raise HTTPException(status_code=400, detail="subjectId tidak ditemukan di sekolah ini")
    except HTTPException:
        await upload.close()
        raise
    except Exception as exc:  # noqa: BLE001
        await upload.close()
        raise _http_from_gql(exc) from exc
    school_id = str(cls["school_id"])

    max_mb = await _cfg_int(
        ctx, access, school_id, "storage.video_max_upload_mb", settings().video_max_upload_mb
    )
    segment_seconds = await _cfg_int(
        ctx,
        access,
        school_id,
        "video.hls_segment_seconds",
        settings().video_hls_segment_seconds,
    )
    rendition_heights = await _cfg_str(
        ctx, access, school_id, "video.rendition_heights", settings().video_rendition_heights
    )

    video_id = uuid.uuid4()
    tmp_dir = Path(tempfile.mkdtemp(prefix="edulink_upload_"))
    tmp_path = tmp_dir / f"source.{ext}"
    total = 0
    head = b""
    try:
        try:
            with open(tmp_path, "wb") as fh:
                while True:
                    chunk = await upload.read(1024 * 1024)
                    if not chunk:
                        break
                    total += len(chunk)
                    if total > max_mb * 1024 * 1024:
                        raise HTTPException(
                            status_code=413, detail=f"Ukuran video maksimal {max_mb} MB"
                        )
                    if len(head) < 16:
                        head += chunk[: 16 - len(head)]
                    fh.write(chunk)
        finally:
            try:
                await upload.close()
            except Exception:  # noqa: BLE001
                pass
        if total == 0:
            raise HTTPException(status_code=400, detail="File video kosong")
        if not sniff_video_bytes(head, ext):
            raise HTTPException(status_code=400, detail="Isi file bukan video yang valid")
        source_key = f"videos/{access.organization_id}/{video_id}/source.{ext}"
        hls_prefix = f"videos/{access.organization_id}/{video_id}/hls"
        try:
            await run_in_threadpool(get_storage().put_file, source_key, tmp_path, mime)
        except Exception as exc:  # noqa: BLE001
            raise _media_error(exc) from exc
    finally:
        shutil.rmtree(tmp_dir, ignore_errors=True)

    try:
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await conn.execute(
                sa_text(
                    "INSERT INTO learning_videos (id, school_id, class_id, subject_id, teacher_id, "
                    "title, description, original_filename, source_mime, source_key, status, "
                    "size_bytes, segment_seconds, hls_prefix) "
                    "VALUES (:id, :sc, :c, :sub, :t, :title, :descr, :fname, :mime, :skey, "
                    "'processing', :size, :seg, :prefix)"
                ),
                {
                    "id": str(video_id),
                    "sc": school_id,
                    "c": str(class_id),
                    "sub": str(subject_id) if subject_id else None,
                    "t": str(access.user_id),
                    "title": title,
                    "descr": description,
                    "fname": safe_name,
                    "mime": mime,
                    "skey": source_key,
                    "size": total,
                    "seg": max(1, min(int(segment_seconds), 30)),
                    "prefix": hls_prefix,
                },
            )
            await conn.commit()
    except Exception as exc:  # noqa: BLE001
        try:
            await run_in_threadpool(get_storage().delete_prefix, f"videos/{access.organization_id}/{video_id}/")
        except Exception:  # noqa: BLE001
            pass
        if isinstance(exc, HTTPException):
            raise
        raise _http_from_gql(exc) from exc

    seg = max(1, min(int(segment_seconds), 30))
    if wait:
        await process_and_update_video(
            ctx.db,
            access.organization_id,
            access.accessible_schools,
            video_id,
            source_key,
            hls_prefix,
            segment_seconds=seg,
            rendition_heights=rendition_heights,
        )
    else:
        background_tasks.add_task(
            process_and_update_video,
            ctx.db,
            access.organization_id,
            access.accessible_schools,
            video_id,
            source_key,
            hls_prefix,
            segment_seconds=seg,
            rendition_heights=rendition_heights,
        )

    row = await _load_video(ctx, access, video_id)
    if row is None:
        raise HTTPException(status_code=500, detail="Video gagal disimpan")
    payload = await _serialize_for(ctx, access, row)
    return JSONResponse(
        status_code=200 if payload["status"] == "ready" else 202,
        content=payload,
    )


@router.post("/videos/{video_id}/retry")
async def retry_video(
    video_id: str,
    request: Request,
    background_tasks: BackgroundTasks,
    wait: bool = Query(False),
) -> JSONResponse:
    ctx, access = await _ctx_access(request)
    _require(access, Permission.ASSESSMENT_WRITE)
    vid = _parse_uuid(video_id, "video_id", required=True)
    row = await _load_video(ctx, access, vid)
    if row is None:
        raise HTTPException(status_code=404, detail="Video tidak ditemukan")
    hls_prefix = row.get("hls_prefix") or f"videos/{access.organization_id}/{vid}/hls"
    seg = int(row.get("segment_seconds") or settings().video_hls_segment_seconds)
    rendition_heights = await _cfg_str(
        ctx, access, str(row["school_id"]), "video.rendition_heights", settings().video_rendition_heights
    )
    async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
        await conn.execute(
            sa_text(
                "UPDATE learning_videos SET status = 'processing', error_message = NULL, "
                "updated_at = now() WHERE id = :id"
            ),
            {"id": str(vid)},
        )
        await conn.commit()
    args = (
        ctx.db,
        access.organization_id,
        access.accessible_schools,
        vid,
        row["source_key"],
        hls_prefix,
    )
    kwargs = {"segment_seconds": seg, "rendition_heights": rendition_heights}
    if wait:
        await process_and_update_video(*args, **kwargs)
    else:
        background_tasks.add_task(process_and_update_video, *args, **kwargs)
    row = await _load_video(ctx, access, vid)
    payload = await _serialize_for(ctx, access, row)
    return JSONResponse(
        status_code=200 if payload["status"] == "ready" else 202,
        content=payload,
    )


# ── streaming publik (tenant via subdomain di URL) ───────────────────────────
def _org_school_ids(trow) -> list[str]:
    """Daftar sekolah aktif org pada DB tenant (via owner read-only) untuk RLS publik."""
    from app.domains.tenant.services.scope import owner_engine_for

    eng = owner_engine_for(trow.db_name)
    try:
        with eng.connect() as conn:
            rows = conn.execute(
                sa_text("SELECT id FROM schools WHERE organization_id = :o AND is_active"),
                {"o": str(trow.id)},
            ).all()
        return [str(r[0]) for r in rows]
    finally:
        eng.dispose()


async def _public_video_row(subdomain: str, video_id: str):
    try:
        vid = uuid.UUID(video_id)
    except ValueError as exc:
        raise HTTPException(status_code=404, detail="Video tidak ditemukan") from exc
    try:
        trow = await tenant_router.catalog.get_by_subdomain(subdomain.lower())
    except TenantNotFoundError as exc:
        raise HTTPException(status_code=404, detail="Tenant tidak ditemukan") from exc
    if not trow.is_active:
        raise HTTPException(status_code=403, detail="Tenant tidak aktif")
    try:
        engine = tenant_router.acquire_by_row(trow)
    except TenantInactiveError as exc:
        raise HTTPException(status_code=403, detail="Tenant tidak aktif") from exc
    # Streaming/embed publik tetap butuh daftar sekolah org agar RLS schools lolos.
    school_ids = await run_in_threadpool(_org_school_ids, trow)
    async with engine.connect() as conn:
        await conn.execute(
            sa_text("SELECT set_config('app.current_organization', :o, false)"),
            {"o": str(trow.id)},
        )
        await conn.execute(
            sa_text("SELECT set_config('app.accessible_schools', :s, false)"),
            {"s": ",".join(str(x) for x in school_ids)},
        )
        row = (
            await conn.execute(
                sa_text(f"SELECT {VIDEO_COLUMNS} FROM learning_videos WHERE id = :id"),
                {"id": str(vid)},
            )
        ).mappings().first()
        await conn.rollback()
    if row is None:
        raise HTTPException(status_code=404, detail="Video tidak ditemukan")
    return trow, dict(row)


def _asset_key(row: dict, asset: str) -> tuple[str, str]:
    """Map path aset HLS ke key MinIO + content-type (whitelist, anti traversal)."""
    if asset in ("", "master.m3u8"):
        prefix = row.get("hls_prefix")
        if not prefix:
            raise HTTPException(status_code=404, detail="Playlist belum tersedia")
        return f"{prefix}/master.m3u8", "application/vnd.apple.mpegurl"
    if asset == "thumb.jpg":
        key = row.get("thumbnail_key")
        if not key:
            raise HTTPException(status_code=404, detail="Thumbnail belum tersedia")
        return str(key), "image/jpeg"
    if asset == "source":
        return str(row["source_key"]), str(row.get("source_mime") or "video/mp4")
    if ".." in asset or asset.startswith("/") or not _SAFE_ASSET.match(asset):
        raise HTTPException(status_code=404, detail="Aset tidak valid")
    prefix = row.get("hls_prefix")
    if not prefix:
        raise HTTPException(status_code=404, detail="Aset belum tersedia")
    ext = Path(asset).suffix.lower()
    ct = {
        ".m3u8": "application/vnd.apple.mpegurl",
        ".ts": "video/mp2t",
        ".m4s": "video/iso.segment",
        ".mp4": "video/mp4",
    }.get(ext, mimetypes.guess_type(asset)[0] or "application/octet-stream")
    return f"{prefix}/{asset}", ct


async def _stream_key(request: Request, key: str, content_type: str, cache_control: str):
    range_header = request.headers.get("range")
    storage = get_storage()
    try:
        obj = await run_in_threadpool(storage.get_object, key, range_header)
    except FileNotFoundError as exc:
        raise HTTPException(status_code=404, detail="Objek tidak ditemukan") from exc
    except ValueError as exc:
        try:
            meta = await run_in_threadpool(storage.head, key)
            total = int(meta["size"]) if meta else 0
        except Exception:  # noqa: BLE001
            total = 0
        raise HTTPException(
            status_code=416,
            detail="Range tidak valid",
            headers={"Content-Range": f"bytes */{total}"},
        ) from exc
    except Exception as exc:  # noqa: BLE001
        raise _media_error(exc) from exc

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
    return StreamingResponse(
        iterate_in_threadpool(storage.iter_body(obj["body"])),
        status_code=status_code,
        headers=headers,
        media_type=content_type,
    )


@router.get("/media/t/{subdomain}/videos/{video_id}/meta")
async def video_meta(subdomain: str, video_id: str, request: Request) -> dict:
    _, row = await _public_video_row(subdomain, video_id)
    cfg = settings()
    payload = serialize_video_row(
        row,
        base_url=_base_url(request),
        subdomain=subdomain,
        frontend_url=cfg.frontend_url,
    )
    return {
        "id": payload["id"],
        "title": payload["title"],
        "description": payload["description"],
        "status": payload["status"],
        "duration_seconds": payload["duration_seconds"],
        "width": payload["width"],
        "height": payload["height"],
        "segments_count": payload["segments_count"],
        "segment_seconds": payload["segment_seconds"],
        "renditions": payload["renditions"],
        "thumbnail_url": payload["thumbnail_url"],
        "hls_url": payload["hls_url"],
    }


async def _serve_video_asset(request: Request, subdomain: str, video_id: str, asset: str):
    _, row = await _public_video_row(subdomain, video_id)
    if asset not in ("", "master.m3u8", "thumb.jpg", "source") and row.get("status") != "ready":
        raise HTTPException(status_code=409, detail="Video masih diproses")
    key, ct = _asset_key(row, asset)
    cache = (
        "public, max-age=31536000, immutable"
        if asset.endswith((".ts", ".m4s", ".jpg"))
        else "public, max-age=60"
    )
    return await _stream_key(request, key, ct, cache)


@router.get("/media/t/{subdomain}/videos/{video_id}")
async def stream_video_root(subdomain: str, video_id: str, request: Request):
    return await _serve_video_asset(request, subdomain, video_id, "")


@router.get("/media/t/{subdomain}/videos/{video_id}/{asset:path}")
async def stream_video_asset(subdomain: str, video_id: str, asset: str, request: Request):
    return await _serve_video_asset(request, subdomain, video_id, asset)


# ── proxy objek MinIO (avatar/chat/materi) ───────────────────────────────────
@router.get("/media/object/{key:path}")
async def stream_object(key: str, request: Request):
    if not _SAFE_KEY.match(key) or ".." in key or not key.startswith(_PUBLIC_KEY_PREFIXES):
        raise HTTPException(status_code=404, detail="Objek tidak ditemukan")
    cache = "public, max-age=86400"
    ct = mimetypes.guess_type(key)[0] or "application/octet-stream"
    try:
        meta = await run_in_threadpool(get_storage().head, key)
    except Exception:  # noqa: BLE001
        raise HTTPException(status_code=503, detail="Penyimpanan file sedang tidak tersedia")
    if meta is None:
        raise HTTPException(status_code=404, detail="Objek tidak ditemukan")
    ct = meta.get("mime") or ct
    return await _stream_key(request, key, ct, cache)
