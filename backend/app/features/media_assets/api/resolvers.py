"""GraphQL mutation for presigned binary uploads.

Binary transfer stays HTTP (PUT to a short-lived presigned MinIO/S3 URL); the
business action later uses the returned ``assetCode``/``key`` in GraphQL
(``updateAvatar(assetCode)``, chat attachments, voice parse, etc.).
"""
from __future__ import annotations

import mimetypes
import re
import uuid
from datetime import datetime, timedelta, timezone
from typing import Any

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.config import settings
from app.core.permissions import Permission
from app.features.assignments.api.types import LearningVideoGql, VideoRenditionGql
from app.features.media_assets.api.types import AssetGql, UploadRequestResult
from app.gateway.adapters import AssetServiceGateway, MediaServiceGateway
from app.gateway.config import domain_enabled
from app.services.storage import StorageError, get_storage
from app.shared.context import TenantContext
from app.shared.errors import AppError, ErrorCategory

_KIND_RULES: dict[str, tuple[str, Permission | None]] = {
    "avatar": ("avatars", None),
    "logo": ("logos", None),
    "chat": ("chat", None),
    "attendance": ("attendance", Permission.ATTENDANCE_WRITE),
    "attendance_voice": ("attendance", Permission.ATTENDANCE_WRITE),
    "material": ("materials", Permission.ASSESSMENT_WRITE),
}
_IMAGE_MIMES = {"image/png", "image/jpeg", "image/jpg", "image/webp"}
_SAFE_EXT = re.compile(r"^[a-z0-9]{1,8}$")


def _extension_for(content_type: str, filename: str) -> str:
    ctype = (content_type or "").split(";", 1)[0].strip().lower()
    known = {
        "image/png": "png",
        "image/jpeg": "jpg",
        "image/jpg": "jpg",
        "image/webp": "webp",
        "image/gif": "gif",
        "application/pdf": "pdf",
        "text/plain": "txt",
        "text/csv": "csv",
        "audio/wav": "wav",
        "audio/x-wav": "wav",
        "audio/mpeg": "mp3",
        "audio/mp4": "m4a",
        "video/mp4": "mp4",
        "video/webm": "webm",
        "application/zip": "zip",
        "application/msword": "doc",
        "application/vnd.openxmlformats-officedocument.wordprocessingml.document": "docx",
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "xlsx",
        "application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
    }
    if ctype in known:
        return known[ctype]
    guessed = mimetypes.guess_extension(ctype or "") or ""
    ext = guessed.lstrip(".").lower()
    if ext and _SAFE_EXT.match(ext):
        return ext
    suffix = (filename.rsplit(".", 1)[1] if "." in filename else "").lower()
    if _SAFE_EXT.match(suffix):
        return suffix
    return "bin"


def _gw_headers(ctx: Any) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _gw_video(r: dict[str, Any]) -> LearningVideoGql:
    return LearningVideoGql(
        id=strawberry.ID(str(r.get("id") or "")),
        class_id=strawberry.ID(str(r.get("class_id") or "")),
        subject_id=strawberry.ID(str(r["subject_id"])) if r.get("subject_id") else None,
        teacher_id=strawberry.ID(str(r.get("teacher_id") or "")),
        title=str(r.get("title") or ""),
        description=r.get("description") or None,
        status=str(r.get("status") or ""),
        error_message=r.get("error_message") or None,
        original_filename=r.get("original_filename") or None,
        source_mime=r.get("source_mime") or None,
        size_bytes=int(r.get("size_bytes") or 0),
        duration_seconds=float(r["duration_seconds"]) if r.get("duration_seconds") is not None else None,
        width=int(r["width"]) if r.get("width") is not None else None,
        height=int(r["height"]) if r.get("height") is not None else None,
        segment_seconds=int(r.get("segment_seconds") or 6),
        segments_count=int(r.get("segments_count") or 0),
        processing_ms=int(r["processing_ms"]) if r.get("processing_ms") is not None else None,
        hls_url=r.get("hls_url") or None,
        master_playlist_url=r.get("master_playlist_url") or None,
        mp4_url=r.get("mp4_url") or None,
        thumbnail_url=r.get("thumbnail_url") or None,
        embed_url=str(r.get("embed_url") or ""),
        watch_url=str(r.get("watch_url") or ""),
        embed_code=str(r.get("embed_code") or ""),
        renditions=[
            VideoRenditionGql(
                name=str(x.get("name") or ""),
                width=int(x.get("width") or 0),
                height=int(x.get("height") or 0),
                bandwidth=int(x.get("bandwidth") or 0),
                playlist_url=str(x.get("playlist_url") or ""),
            )
            for x in (r.get("renditions") or [])
        ],
        created_at=str(r.get("created_at") or ""),
        updated_at=str(r.get("updated_at") or ""),
    )


def _gw_asset(r: dict[str, Any]) -> AssetGql:
    return AssetGql(
        id=strawberry.ID(str(r.get("id") or "")),
        code=str(r.get("code") or ""),
        filename=str(r.get("filename") or ""),
        media_kind=str(r.get("media_kind") or ""),
        content_type=str(r.get("content_type") or ""),
        original_size_bytes=int(r.get("original_size_bytes") or 0),
        size_bytes=int(r.get("size_bytes") or 0),
        width=int(r["width"]) if r.get("width") is not None else None,
        height=int(r["height"]) if r.get("height") is not None else None,
        duration_seconds=float(r["duration_seconds"]) if r.get("duration_seconds") is not None else None,
        compressed=bool(r.get("compressed")),
        content_url=str(r.get("content_url") or ""),
        created_at=str(r.get("created_at") or ""),
        updated_at=str(r.get("updated_at") or ""),
    )


@strawberry.type
class MediaAssetsQuery:
    @strawberry.field
    async def videos(
        self, info: "strawberry.Info", class_id: strawberry.ID | None = None,
    ) -> list[LearningVideoGql]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.CLASS_READ)
        if not (domain_enabled("media") and ctx._token()):
            return []
        try:
            rows = await MediaServiceGateway().videos(
                token=ctx._token() or "",
                class_id=str(class_id) if class_id else None,
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return [_gw_video(r) for r in rows]

    @strawberry.field
    async def asset(self, info: "strawberry.Info", code: str) -> AssetGql:
        ctx: TenantContext = info.context
        await ctx.authenticate()
        if not (domain_enabled("asset") and ctx._token()):
            raise GraphQLError("Fitur asset gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row = await AssetServiceGateway().asset(
                token=ctx._token() or "", code=code, request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_asset(row)


@strawberry.type
class MediaAssetsMutation:
    @strawberry.mutation
    async def request_upload(
        self,
        info: "strawberry.Info",
        kind: str = "avatar",
        content_type: str = "image/png",
        filename: str = "",
    ) -> UploadRequestResult:
        """Return a short-lived presigned PUT URL for binary upload."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()

        normalized_kind = (kind or "").strip().lower()
        rule = _KIND_RULES.get(normalized_kind)
        if rule is None:
            raise GraphQLError(
                "kind upload tidak dikenal",
                extensions={"code": "VALIDATION_FAILED"},
            )
        prefix, permission = rule
        if permission is not None:
            require_permission(access, permission)

        ctype = (content_type or "").split(";", 1)[0].strip().lower()
        if not ctype or "/" not in ctype:
            raise GraphQLError(
                "contentType tidak valid",
                extensions={"code": "VALIDATION_FAILED"},
            )
        if normalized_kind in {"avatar", "logo"} and ctype not in _IMAGE_MIMES:
            raise GraphQLError(
                "avatar/logo harus PNG, JPEG, atau WebP",
                extensions={"code": "VALIDATION_FAILED"},
            )

        ext = _extension_for(ctype, filename or "")
        key = f"{prefix}/{uuid.uuid4().hex}.{ext}"
        ttl = max(60, int(settings().presigned_upload_ttl_seconds))
        try:
            upload_url = get_storage().presigned_put_url(key, ctype, expires_seconds=ttl)
        except StorageError as exc:
            raise AppError(
                code="STORAGE_UNAVAILABLE",
                message="Penyimpanan file sedang tidak tersedia",
                category=ErrorCategory.EXTERNAL,
            ) from exc
        except Exception as exc:  # noqa: BLE001 — boto/config unavailable
            raise AppError(
                code="STORAGE_UNAVAILABLE",
                message="Penyimpanan file sedang tidak tersedia",
                category=ErrorCategory.EXTERNAL,
            ) from exc
        expires_at = (datetime.now(timezone.utc) + timedelta(seconds=ttl)).isoformat()
        return UploadRequestResult(
            upload_url=upload_url,
            asset_code=strawberry.ID(key),
            key=key,
            expires_at=expires_at,
        )

    @strawberry.mutation
    async def retry_video_transcode(
        self, info: "strawberry.Info", video_id: strawberry.ID,
    ) -> LearningVideoGql:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if not (domain_enabled("media") and ctx._token()):
            raise GraphQLError("Fitur media gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row = await MediaServiceGateway().retry_video(
                token=ctx._token() or "", video_id=str(video_id),
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_video(row)

    @strawberry.mutation
    async def delete_video(self, info: "strawberry.Info", video_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if not (domain_enabled("media") and ctx._token()):
            raise GraphQLError("Fitur media gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            return await MediaServiceGateway().delete_video(
                token=ctx._token() or "", video_id=str(video_id),
                request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc

    @strawberry.mutation
    async def compress_asset(self, info: "strawberry.Info", code: str) -> AssetGql:
        ctx: TenantContext = info.context
        await ctx.authenticate()
        if not (domain_enabled("asset") and ctx._token()):
            raise GraphQLError("Fitur asset gateway belum diaktifkan", extensions={"code": "SERVICE_UNAVAILABLE"})
        try:
            row = await AssetServiceGateway().compress_asset(
                token=ctx._token() or "", code=code, request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_asset(row)
