"""Tipe GraphQL feature people (plans/33) — dipindah verbatim dari `app.api.graphql.tenant`; nama field/tipe GraphQL tidak berubah."""
from __future__ import annotations

import strawberry

# StudentDetailType mereferensikan EnrollmentType milik academics (satu arah people -> academics; academics tidak mengimpor people).
from app.features.academics.api.types import EnrollmentType  # noqa: F401


@strawberry.type
class StudentType:
    id: strawberry.ID
    nis: str
    full_name: str
    current_school_id: strawberry.ID | None


@strawberry.input
class CreateStudentArgs:
    nis: str
    full_name: str
    gender: str | None = None
    school_id: strawberry.ID | None = None          # jika null = org-level pool


@strawberry.input
class CreateGuardianArgs:
    full_name: str
    phone: str | None = None
    relationship: str | None = None                  # ayah|ibu|wali
    occupation: str | None = None


@strawberry.input
class StudentImportRowInput:
    nis: str
    full_name: str
    gender: str | None = None
    birth_date: str | None = None
    birth_place: str | None = None
    address: str | None = None
    class_name: str | None = None
    guardian_name: str | None = None
    guardian_phone: str | None = None
    guardian_relationship: str | None = None


@strawberry.type
class ImportPreviewRowType:
    row: int
    ok: bool
    reasons: list[str]


@strawberry.type
class ImportPreviewResult:
    total: int
    valid: int
    errors: list[ImportPreviewRowType]
    missing_columns: list[str]
    unmapped: list[str]
    """Baris valid (JSON) — dipakai form confirm; kosong untuk preview CSV lama bila tak diisi."""
    valid_rows_json: str = "[]"


@strawberry.type
class ImportConfirmResult:
    created: int
    updated: int
    skipped: int
    errors: list[ImportPreviewRowType]


@strawberry.type
class ImportJobType:
    id: strawberry.ID
    filename: str | None
    status: str
    total: int
    created_count: int
    updated_count: int
    skipped_count: int
    created_at: str


@strawberry.type
class ActivationIssued:
    code: str
    role: str


@strawberry.type
class GuardianOut:
    id: strawberry.ID
    full_name: str
    phone: str | None
    relationship: str | None


@strawberry.type
class TeacherOut:
    id: strawberry.ID
    user_id: strawberry.ID
    full_name: str
    email: str
    nip: str | None


@strawberry.type
class ActivationCodeOut:
    code: str
    role: str
    status: str
    target_nis: str | None = None
    expires_at: str | None = None


@strawberry.type
class StudentDetailType:
    id: strawberry.ID
    nis: str
    nisn: str | None
    full_name: str
    gender: str | None
    birth_date: str | None
    current_school_id: strawberry.ID | None
    enrollments: list[EnrollmentType]
    guardians: list[GuardianOut]
    preferred_name: str | None = None
