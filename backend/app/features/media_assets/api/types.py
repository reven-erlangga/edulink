"""Types for the presigned upload GraphQL contract."""
from __future__ import annotations

import strawberry


@strawberry.type
class UploadRequestResult:
    upload_url: str
    asset_code: strawberry.ID
    key: str
    expires_at: str


@strawberry.type
class AssetGql:
    id: strawberry.ID
    code: str
    filename: str
    media_kind: str
    content_type: str
    original_size_bytes: int
    size_bytes: int
    width: int | None
    height: int | None
    duration_seconds: float | None
    compressed: bool
    content_url: str
    created_at: str
    updated_at: str
