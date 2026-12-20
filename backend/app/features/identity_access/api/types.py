"""Tipe GraphQL feature identity_access (plans/33) — dipindah verbatim
dari `app.api.graphql.tenant`; nama field/tipe GraphQL tidak berubah."""
from __future__ import annotations

import strawberry


@strawberry.type
class RoleType:
    role: str
    school_id: strawberry.ID | None


@strawberry.type
class UserType:
    id: strawberry.ID
    full_name: str
    email: str
    phone: str | None
    is_active: bool
    roles: list[RoleType]


@strawberry.type
class InvitationType:
    id: strawberry.ID
    full_name: str
    email: str | None
    phone: str | None
    role: str
    school_id: strawberry.ID | None
    status: str
    expires_at: str
    created_at: str


@strawberry.type
class SessionType:
    id: strawberry.ID
    device: str | None
    ip: str | None
    user_agent: str | None = None
    expires_at: str
    created_at: str


@strawberry.type
class ImportErrorType:
    row: int
    reason: str


@strawberry.type
class ImportResultType:
    created: int
    errors: list[ImportErrorType]


@strawberry.type
class RoleMatrixType:
    role: str
    permissions: list[str]


@strawberry.type
class MeType:
    user_id: strawberry.ID
    organization_id: strawberry.ID
    full_name: str
    email: str
    phone: str | None
    photo_url: str | None
    roles: list[RoleType]
    permissions: list[str]
    accessible_school_ids: list[strawberry.ID]


@strawberry.input
class LoginArgs:
    subdomain: str | None = None
    email: str
    password: str


@strawberry.type
class AuthPayload:
    access_token: str
    refresh_token: str


@strawberry.input
class ImportUserInput:
    fullName: str
    email: str
    phone: str | None = None
    role: str = "student"
    schoolId: strawberry.ID | None = None


# Dipindah bersama identity_access karena juga dipakai resolver aktivasi
# yang masih di tenant.py (`activate_code`/`activate_student_account`);
# tenant.py me-re-export nama ini dari sini.
@strawberry.type
class StudentActivationOK:
    ok: bool
    user_id: strawberry.ID
