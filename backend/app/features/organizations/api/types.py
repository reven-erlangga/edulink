"""Tipe GraphQL feature organizations (plans/33) — dipindah verbatim dari `app.api.graphql.tenant`; nama field/tipe GraphQL tidak berubah."""
from __future__ import annotations

import strawberry


@strawberry.type
class SchoolType:
    id: strawberry.ID
    name: str
    code: str


@strawberry.type
class DpaStatusType:
    accepted: bool
    version: str
    document_hash: str
    accepted_at: str | None = None
    accepted_by_name: str | None = None


@strawberry.type
class TenantSummaryType:
    """Ringkasan tenant publik untuk resolusi middleware client (plans/30 §5.7).
    Sengaja hanya id/slug/name/status — db_name tidak pernah terekspos."""

    id: strawberry.ID
    slug: str
    name: str
    status: str
    logo_url: str | None = None


@strawberry.type
class PlanInfoType:
    code: str
    name: str
    max_schools: int | None
    max_students: int | None
    features: list[str]
