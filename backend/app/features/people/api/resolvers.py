"""Resolver GraphQL feature people (plans/33).

SQL tinggal di `app.features.people.infrastructure.repository`
resolver ini
memegang auth, guard permission, orkestrasi bisnis, batas transaksi
(`pinned_session`/`commit`), efek samping audit, dan pemetaan ke tipe GraphQL.
"""
from __future__ import annotations

import asyncio
import json
import logging
import os
import uuid
from typing import Any

import httpx
import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services import auth as auth_service
from app.domains.tenant.services.auth import AuthError
from app.domains.tenant.services.scope import pinned_session
from app.features.academics.api.types import EnrollmentType
from app.features.identity_access.api.resolvers import _auth_error
from app.features.identity_access.api.types import StudentActivationOK
from app.features.people.api.types import (
    ActivationCodeOut,
    ActivationIssued,
    CreateGuardianArgs,
    CreateStudentArgs,
    GuardianOut,
    ImportConfirmResult,
    ImportJobType,
    ImportPreviewResult,
    ImportPreviewRowType,
    StudentDetailType,
    StudentImportRowInput,
    StudentType,
    TeacherOut,
)
from app.features.people.infrastructure import repository as people_repo
from app.gateway.adapters import PlatformServiceGateway
from app.gateway.config import domain_enabled
from app.shared.context import TenantContext
from app.shared.errors import AppError
from app.shared.graphql_ids import gid, gid_opt

logger = logging.getLogger("edulink.people.activation")


async def _notify_platform_activation_completed(code: str, email: str = "", full_name: str = "") -> None:
    """Best-effort bridge to the platform Temporal activation workflow.

    After the monolith finishes a student/parent activation (account created
    in the tenant DB), notify the platform service so it can mark its code
    used and signal the workflow to send the confirmation email. Failures are
    logged by exception type only and never fail the user-facing activation.
    """
    secret = os.getenv("PLATFORM_INTERNAL_SECRET") or ""
    if not secret:
        try:
            from app.core.config import settings as _settings

            secret = _settings().platform_internal_secret or ""
        except Exception:  # noqa: BLE001
            secret = ""
    if not secret:
        return
    try:
        from app.core.config import settings as _settings2

        base = (_settings2().platform_service_url or "").rstrip("/")
    except Exception:  # noqa: BLE001
        return
    if not base:
        return
    try:
        async with httpx.AsyncClient(timeout=5.0) as client:
            resp = await client.post(
                f"{base}/api/v1/activation-codes/signal-completed",
                json={"code": code, "email": email, "full_name": full_name},
                headers={"X-Internal-Secret": secret},
            )
        if resp.status_code >= 400:
            logger.warning("platform activation signal http_status=%s", resp.status_code)
    except Exception as exc:  # noqa: BLE001
        logger.warning("platform activation signal failed error=%s", type(exc).__name__)


def _gw_headers(info: "strawberry.Info") -> dict[str, str]:
    return dict(info.context.request.headers)


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


async def _build_students_csv(info: "strawberry.Info", school_id: strawberry.ID | None = None) -> str:
    """Export siswa (CSV, header = template import) — round-trip: hasil export
    bisa langsung di-preview/di-import kembali (plans/06 MVP #9)."""
    import csv as _csv
    import io as _io

    ctx: TenantContext = info.context
    access = await ctx.authenticate()
    require_permission(access, Permission.STUDENT_READ)
    sid: str | None = None
    if school_id is not None:
        try:
            sid_uuid = uuid.UUID(str(school_id))
        except ValueError as exc:
            raise GraphQLError("school_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
        if sid_uuid not in access.accessible_schools:
            raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        sid = str(sid_uuid)
    async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
        rows = await people_repo.fetch_students_for_export(
            conn, str(access.organization_id), sid,
            [str(s) for s in access.accessible_schools],
        )
    out = _io.StringIO()
    w = _csv.writer(out, delimiter=";")
    w.writerow(["NIS", "NISN", "Nama Lengkap", "L/P", "Tanggal Lahir", "Tempat Lahir",
                "Alamat", "Agama", "Tahun Masuk", "Kelas", "Nama Wali", "HP Wali", "Hubungan"])
    for r in rows:
        bd = r.get("birth_date")
        w.writerow([
            r.get("nis") or "", r.get("nisn") or "", r.get("full_name") or "",
            (r.get("gender") or "")[:1].upper(),
            bd.strftime("%d/%m/%Y") if bd else "",
            r.get("birth_place") or "", r.get("address") or "", r.get("religion") or "",
            r.get("entry_year") or "", r.get("class_name") or "",
            r.get("guardian_name") or "", r.get("guardian_phone") or "", r.get("guardian_relationship") or "",
        ])
    return out.getvalue()



@strawberry.type
class PeopleQuery:
    @strawberry.field
    async def students(self, info: "strawberry.Info", search: str | None = None, limit: int = 50) -> list[StudentType]:
        """`student.read` — hasil dibatasi RLF pin (students berorg-scope)
        + filter school aktif bila school-level roles berarti scope school saja."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_READ)
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().students(
                    token=ctx._token() or "", search=search, limit=limit,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                StudentType(
                    id=gid(r.get("id")),
                    nis=str(r.get("nis") or ""),
                    full_name=str(r.get("full_name") or ""),
                    current_school_id=None,
                )
                for r in rows_gw
            ]

        engine = ctx.db
        scope_sql, scope_params = access.students_scope()

        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_students(
                conn, search, limit, scope_sql, scope_params, access.has_org_role,
                [str(s) for s in access.accessible_schools],
            )
        return [
            StudentType(id=gid(r["id"]), nis=r["nis"], full_name=r["full_name"],
                        current_school_id=gid_opt(r["current_school_id"]))
            for r in rows
        ]


    @strawberry.field
    async def guardians(self, info: "strawberry.Info") -> list[GuardianOut]:
        """Guard `user.read` + staff-only (08 §8.5: parent/teacher = own-scope →
        sampe list-all itu berbahaya
        narrowing own-class menyusul P2)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_READ)
        private = set(access.roles) & {"teacher", "student", "parent"}
        if private:
            raise GraphQLError(
                "list wali untuk staff saja", extensions={"code": "PERMISSION_DENIED"}
            )
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().parents(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                GuardianOut(
                    id=gid(r.get("id")),
                    full_name=str(r.get("full_name") or ""),
                    phone=r.get("phone"),
                    relationship=r.get("relationship"),
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_guardians(conn)
        return [GuardianOut(id=gid(r["id"]), full_name=r["full_name"], phone=r["phone"], relationship=r["relationship"]) for r in rows]


    @strawberry.field
    async def teachers(self, info: "strawberry.Info") -> list[TeacherOut]:
        """Guard `user.read`; school-level user hanya melihat teachers yang
        memegang role teacher di sekolah dalam snapshot
        org-level semua."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.USER_READ)
        private = set(access.roles) & {"student", "parent", "teacher"}
        if private:
            raise GraphQLError(
                "list guru untuk staff saja", extensions={"code": "PERMISSION_DENIED"}
            )
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().teachers(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                TeacherOut(
                    id=gid(r.get("id")),
                    user_id=gid(r.get("user_id")),
                    full_name=str(r.get("full_name") or ""),
                    email=str(r.get("email") or ""),
                    nip=r.get("nip"),
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_teachers(
                conn, access.has_org_role, [str(s) for s in access.accessible_schools],
            )
        return [TeacherOut(id=gid(r["id"]), user_id=gid(r["user_id"]), full_name=r["full_name"],
                           email=r["email"], nip=r["nip"]) for r in rows]


    @strawberry.field
    async def guardian_links(self, info: "strawberry.Info", student_id: strawberry.ID) -> list[GuardianOut]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_READ)
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().guardian_links(
                    token=ctx._token() or "", student_id=str(student_id),
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                GuardianOut(
                    id=gid(r.get("guardian_id")),
                    full_name=str(r.get("full_name") or ""),
                    phone=r.get("phone"),
                    relationship=r.get("relationship"),
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_guardian_links(conn, str(student_id))
        return [GuardianOut(id=gid(r["id"]), full_name=r["full_name"], phone=r["phone"], relationship=r["relationship"]) for r in rows]


    @strawberry.field
    async def student_detail(self, info: "strawberry.Info", student_id: strawberry.ID) -> StudentDetailType:
        """US-10: biodata + enrollments + wali (guard student.read + students_scope)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_READ)
        engine = ctx.db
        scope_sql, scope_params = access.students_scope()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            s = await people_repo.fetch_student_detail_row(conn, str(student_id), scope_sql, scope_params)
            if s is None:
                raise GraphQLError("siswa tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            enr = await people_repo.fetch_student_enrollments(conn, str(student_id))
            g = await people_repo.fetch_guardian_links(conn, str(student_id))
        return StudentDetailType(
            id=gid(s["id"]), nis=s["nis"], nisn=s["nisn"], full_name=s["full_name"], gender=s["gender"],
            birth_date=str(s["birth_date"]) if s["birth_date"] else None, current_school_id=gid_opt(s["current_school_id"]),
            preferred_name=s["preferred_name"],
            enrollments=[EnrollmentType(id=gid(r["id"]), student_id=gid(r["student_id"]), student_nis=r["nis"], student_name=r["full_name"],
                                        class_id=gid(r["class_id"]), class_name=r["name"], academic_year_id=gid(r["academic_year_id"]), status=r["status"]) for r in enr],
            guardians=[GuardianOut(id=gid(r["id"]), full_name=r["full_name"], phone=r["phone"], relationship=r["relationship"]) for r in g],
        )


    @strawberry.field
    async def activation_codes(
        self, info: "strawberry.Info", status: str | None = None
    ) -> list[ActivationCodeOut]:
        """US-04/05: daftar kode aktivasi untuk cetak kartu (guard student.create)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_activation_codes(conn, status)
        return [
            ActivationCodeOut(
                code=r["code"], role=r["role"], status=r["status"], target_nis=r["nis"],
                expires_at=r["expires_at"].isoformat() if r["expires_at"] else None,
            )
            for r in rows
        ]


    @strawberry.field
    async def student_import_template(self, info: "strawberry.Info") -> str:
        """US-11: template CSV resmi — header + 2 contoh baris (delimiter ;)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        return ("NIS;NISN;Nama Lengkap;L/P;Tanggal Lahir;Tempat Lahir;Alamat;Tahun Masuk;"
                "Kelas;Nama Wali;HP Wali;Hubungan\n"
                "2024001;;Ahmad Fauzi;L;12/01/2013;Bandung;Jl. Mawar 1;2024;VII A;Budi;081212345678;Ayah\n"
                "2024002;;Siti Aisyah;P;03/05/2013;Jakarta;Jl. Melati 2;2024;VII A;Rina;081298765432;Ibu\n")


    @strawberry.field
    async def export_students_csv(
        self, info: "strawberry.Info", school_id: strawberry.ID | None = None
    ) -> str:
        return await _build_students_csv(info, school_id)


    @strawberry.field
    async def export_students_zip(
        self, info: "strawberry.Info", school_id: strawberry.ID | None = None
    ) -> str:
        """Export siswa sebagai ZIP base64 (siswa.csv + manifest.json) — paket
        round-trip yang bisa langsung dipakai ulang oleh previewStudentImportFile."""
        import base64 as _b64
        import io as _io
        import zipfile as _zip
        from datetime import datetime, timezone

        csv_text = await _build_students_csv(info, school_id)
        manifest = {
            "exported_at": datetime.now(timezone.utc).isoformat(),
            "school_id": str(school_id) if school_id else None,
            "files": ["siswa.csv"],
            "format": "edulink-students-export-v1",
        }
        buf = _io.BytesIO()
        with _zip.ZipFile(buf, "w", _zip.ZIP_DEFLATED) as zf:
            zf.writestr("siswa.csv", csv_text)
            zf.writestr("manifest.json", json.dumps(manifest, ensure_ascii=False, indent=2))
        return _b64.b64encode(buf.getvalue()).decode()

    @strawberry.field
    async def student_import_jobs(self, info: "strawberry.Info", limit: int = 20) -> list[ImportJobType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_student_import_jobs(conn, limit)
        return [ImportJobType(id=gid(r["id"]), filename=r["filename"], status=r["status"], total=int(r["total"]),
                              created_count=int(r["created_count"]), updated_count=int(r["updated_count"]), skipped_count=int(r["skipped_count"]),
                              created_at=r["created_at"].isoformat() if r["created_at"] else "") for r in rows]


    @strawberry.field
    async def my_children(self, info: "strawberry.Info") -> list[StudentType]:
        """Guardian → linked children (US-60 parent dashboard, W1)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_READ)
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().my_children(
                    token=ctx._token() or "", request_headers=_gw_headers(info)
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [
                StudentType(
                    id=gid(r.get("student_id") or r.get("id")),
                    nis=str(r.get("nis") or ""),
                    full_name=str(r.get("preferred_name") or r.get("full_name") or ""),
                    current_school_id=None,
                )
                for r in rows_gw
            ]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_my_children(conn, str(access.user_id))
        return [StudentType(id=gid(r["id"]), nis=r["nis"], full_name=r["full_name"],
                            current_school_id=gid_opt(r["current_school_id"])) for r in rows]


@strawberry.type
class PeopleMutation:
    @strawberry.mutation
    async def create_student(self, info: "strawberry.Info", args: CreateStudentArgs) -> StudentType:
        """`student.create` (school admin/principal/org) — RLS via pin session."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)

        if args.school_id is not None:
            from uuid import UUID as UUID_
            school = UUID_(str(args.school_id))
            if school not in access.accessible_schools:
                raise GraphQLError(
                    "Sekolah di luar scope access", extensions={"code": "PERMISSION_DENIED"}
                )
        else:
            school = None

        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            dup = await people_repo.student_nis_exists(conn, str(access.organization_id), args.nis)
            if dup:
                raise GraphQLError(
                    f"NIS '{args.nis}' sudah digunakan", extensions={"code": "CONFLICT"}
                )
            student_id = uuid.uuid4()
            await people_repo.insert_student(
                conn, student_id, str(access.organization_id),
                str(school) if school else None, args.nis,
                args.full_name, args.gender,
            )
            await conn.commit()
        return StudentType(id=gid(student_id), nis=args.nis,
                           full_name=args.full_name,
                           current_school_id=gid_opt(school))


    @strawberry.mutation
    async def create_guardian(self, info: "strawberry.Info", args: CreateGuardianArgs) -> strawberry.ID:
        """Guardian (ortu/wali) — guard `student.create` (paired flow entri siswa)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        engine = ctx.db
        guardian_id = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await people_repo.insert_guardian(
                conn, guardian_id, str(access.organization_id), args.full_name,
                args.phone, args.relationship, args.occupation,
            )
            await conn.commit()
        return strawberry.ID(str(guardian_id))


    @strawberry.mutation
    async def issue_activation_code(
        self, info: "strawberry.Info",
        role: str,                                     # student|parent
        student_id: strawberry.ID | None = None,
        guardian_id: strawberry.ID | None = None,
    ) -> ActivationIssued:
        """Kartu aktivasi (`10` §10.3) — guard `student.create`; school scope dari siswa."""
        if role not in ("student", "parent"):
            raise GraphQLError(
                "role harus student|parent", extensions={"code": "BAD_REQUEST"}
            )
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)

        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            school_id = None
            target_id = None
            if role == "student":
                if student_id is None:
                    raise GraphQLError(
                        "studentId wajib", extensions={"code": "BAD_REQUEST"}
                    )
                row = await people_repo.fetch_student_school_row(conn, str(student_id))
                if row is None:
                    raise GraphQLError(
                        "siswa tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"}
                    )
                target_id = uuid.UUID(str(student_id))
                school_id = row["current_school_id"]
                if school_id is None:
                    raise GraphQLError(
                        "siswa belum ter-enroll di sekolah — enroll dulu",
                        extensions={"code": "PRECONDITION_FAILED"},
                    )
                school_uuid = school_id if isinstance(school_id, uuid.UUID) else uuid.UUID(str(school_id))
                if school_uuid not in access.accessible_schools:
                    raise GraphQLError(
                        "sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"}
                    )
            else:  # parent
                if guardian_id is not None:
                    row = await people_repo.fetch_guardian_organization_row(conn, str(guardian_id))
                    if row is None or str(row["organization_id"]) != str(access.organization_id):
                        raise GraphQLError(
                            "guardian tidak ditemukan", extensions={"code": "NOT_FOUND"}
                        )
                    target_id = uuid.UUID(str(guardian_id))

            import secrets
            code = "EDU" + secrets.token_hex(3).upper()
            await people_repo.insert_activation_code(
                conn, str(access.organization_id),
                school_id, code, role,
                str(target_id) if target_id else None,
                str(access.user_id),
            )
            await conn.commit()
        return ActivationIssued(code=code, role=role)


    @strawberry.mutation
    async def activate_code(
        self, info: "strawberry.Info", code: str, email: str, password: str,
        full_name: str | None = None, phone: str | None = None,
        subdomain: str | None = None,
        consent_type: str | None = None, policy_version: str | None = None,
        student_id: strawberry.ID | None = None,
    ) -> StudentActivationOK:
        """Self-service aktivasi kartu (TANPA auth) — `10` §10.3–10.4 + US-05 consent gate.

        - Cek expiry 7 hari (US-04 AC3).
        - Untuk parent wajib consent (consent_type+policy_version) → tulis consent_records.
        """
        from app.db.tenant_router import router as tenant_router
        from app.domains.tenant.services.auth import (
            _owner_engine as auth_owner_engine,
        )

        sd = (subdomain or info.context.subdomain_hint())
        if not sd:
            raise GraphQLError(
                "subdomain diperlukan", extensions={"code": "BAD_REQUEST"}
            )
        row = None
        try:
            row = await tenant_router.catalog.get_by_subdomain(sd.strip().lower())
        except Exception as e:
            raise GraphQLError(
                "tenant tidak dikenal", extensions={"code": "TENANT_NOT_FOUND"}
            ) from e
        if row is None or not row.is_active:
            raise GraphQLError(
                "tenant tidak aktif", extensions={"code": "TENANT_SUSPENDED"}
            )


        engine = auth_owner_engine(row.db_name)  # owner conn (controlled bypass + audit)
        user_id = uuid.uuid4()
        with engine.begin() as conn:
            code_row = people_repo.fetch_activation_code_by_code(conn, code.strip().upper())
            if code_row is None:
                raise GraphQLError(
                    "kode tidak valid", extensions={"code": "NOT_FOUND"}
                )
            org_id, school_id, role, target_id, status, expires_at = (
                code_row["organization_id"], code_row["school_id"], code_row["role"],
                code_row["target_id"], code_row["status"], code_row["expires_at"],
            )

            if status != "unused":
                raise GraphQLError(
                    "kode sudah dipakai, minta kode baru ke admin", extensions={"code": "CONFLICT"}
                )
            if expires_at is not None:
                from datetime import datetime as _dt
                from datetime import timezone as _tz

                exp = expires_at
                if exp.tzinfo is None:
                    exp = exp.replace(tzinfo=_tz.utc)
                if exp < _dt.now(_tz.utc):
                    raise GraphQLError(
                        "kode kedaluwarsa (>7 hari), minta reset ke admin", extensions={"code": "TOKEN_EXPIRED"}
                    )
            if role == "parent" and not consent_type:
                raise GraphQLError(
                    "persetujuan wali wajib dicentang", extensions={"code": "CONSENT_REQUIRED"}
                )

            email_norm = email.strip().lower()
            dup = people_repo.user_email_exists(conn, str(org_id), email_norm)
            if dup:
                raise GraphQLError(
                    "email sudah digunakan", extensions={"code": "CONFLICT"}
                )
            fullname = full_name or "Pengguna Baru"
            from argon2 import PasswordHasher as _Argon2Ph

            pw_hash = _Argon2Ph().hash(password)

            if role != "student":
                people_repo.insert_user(
                    conn, user_id, str(org_id), email_norm,
                    pw_hash, fullname, phone,
                )
                people_repo.update_guardian_user(
                    conn, user_id, phone, str(target_id) if target_id else None,
                )
            else:  # student
                school_id = school_id or people_repo.fetch_student_school_id(conn, str(target_id))
                if school_id is None:
                    raise GraphQLError(
                        "siswa belum ter-enroll — tidak bisa meng-user-kan",
                        extensions={"code": "PRECONDITION_FAILED"},
                    )
                people_repo.insert_user(
                    conn, user_id, str(org_id), email_norm,
                    pw_hash, fullname, phone,
                )
                people_repo.update_student_user(conn, user_id, str(target_id))
            if role == "parent":
                people_repo.insert_parent_role(conn, str(org_id), user_id)
            else:
                if school_id is None:
                    raise GraphQLError(
                        "siswa belum ter-enroll — tidak bisa meng-user-kan",
                        extensions={"code": "PRECONDITION_FAILED"},
                    )
                people_repo.insert_student_role(conn, str(org_id), user_id, school_id)
            people_repo.mark_activation_code_used(conn, user_id, code.strip().upper())
            if role == "parent":
                # US-05 consent gate: simpan bukti persetujuan wali (11 §11.4)
                people_repo.insert_consent_record(
                    conn, str(org_id), user_id,
                    str(student_id) if student_id else None,
                    consent_type or "parental_consent",
                    policy_version or "v1",
                )
        # audit — TERPISAH dari txn utk FK (users row sudah commit)
        from app.domains.tenant.services import audit as tenant_audit

        tenant_audit.audit(
            action="activation.used",
            actor_user_id=user_id,
            organization_id=org_id,
            school_id=school_id,
            entity_type="activation_codes",
            after={"role": role, "user_id": str(user_id), "code": code.strip().upper(),
                   "consent": bool(role == "parent")},
        )
        await _notify_platform_activation_completed(
            code.strip().upper(), email=email_norm, full_name=fullname,
        )
        return StudentActivationOK(ok=True, user_id=strawberry.ID(str(user_id)))


    @strawberry.mutation
    async def activate_student_account(
        self, info: "strawberry.Info", nis: str, code: str, password: str,
        subdomain: str | None = None, full_name: str | None = None,
    ) -> StudentActivationOK:
        """US-04: NIS + kode → set password (tanpa email)."""
        sd = (subdomain or info.context.subdomain_hint())
        if not sd:
            raise GraphQLError("subdomain diperlukan", extensions={"code": "BAD_REQUEST"})
        try:
            # Sync helper uses asyncio.run internally to resolve the tenant;
            # run it in a thread so it does not collide with the request loop.
            uid = await asyncio.to_thread(
                auth_service.activate_student_by_nis, sd, nis, code, password, full_name,
            )
        except AuthError as e:
            raise _auth_error(e) from e
        await _notify_platform_activation_completed(code.strip().upper(), full_name=full_name or "")
        return StudentActivationOK(ok=True, user_id=strawberry.ID(str(uid)))


    @strawberry.mutation
    async def link_guardian(
        self, info: "strawberry.Info", student_id: strawberry.ID, guardian_id: strawberry.ID,
        is_primary: bool = False,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_UPDATE)
        if domain_enabled("platform") and ctx._token():
            try:
                await PlatformServiceGateway().link_guardian(
                    token=ctx._token() or "", student_id=str(student_id),
                    guardian_id=str(guardian_id), is_primary=is_primary,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return True
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await people_repo.upsert_student_guardian_link(
                conn, str(access.organization_id),
                str(student_id), str(guardian_id), is_primary,
            )
            await conn.commit()
        return True


    @strawberry.mutation
    async def unlink_guardian(self, info: "strawberry.Info", student_id: strawberry.ID, guardian_id: strawberry.ID) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_UPDATE)
        if domain_enabled("platform") and ctx._token():
            try:
                return await PlatformServiceGateway().unlink_guardian(
                    token=ctx._token() or "", student_id=str(student_id),
                    guardian_id=str(guardian_id), request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            await people_repo.delete_student_guardian_link(conn, str(student_id), str(guardian_id))
            await conn.commit()
        return True


    @strawberry.mutation
    async def update_student(
        self, info: "strawberry.Info", student_id: strawberry.ID,
        full_name: str | None = None, gender: str | None = None,
        birth_date: str | None = None, nisn: str | None = None,
        preferred_name: str | None = None,
    ) -> bool:
        """US-10: update boleh walau sudah ada nilai/tagihan — historis milik student_id."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_UPDATE)
        sets: list[str] = []
        params: dict[str, Any] = {"s": str(student_id), "o": str(access.organization_id)}
        if full_name is not None:
            if not full_name.strip():
                raise GraphQLError("nama tidak boleh kosong", extensions={"code": "BAD_REQUEST"})
            sets.append("full_name = :fn")
            params["fn"] = full_name.strip()
        if gender is not None:
            g = gender.strip().upper()
            if g not in ("L", "P", ""):
                raise GraphQLError("gender harus L/P", extensions={"code": "BAD_REQUEST"})
            sets.append("gender = :g")
            params["g"] = g or None
        if birth_date is not None:
            if birth_date.strip():
                from datetime import date as _d
                try:
                    _y, _m, _dd = birth_date.strip().split("-")
                    params["bd"] = _d(int(_y), int(_m), int(_dd))
                except ValueError:
                    raise GraphQLError(
                        "birth_date harus YYYY-MM-DD", extensions={"code": "BAD_REQUEST"}) from None
                sets.append("birth_date = :bd")
            else:
                sets.append("birth_date = NULL")
        if nisn is not None:
            sets.append("nisn = :nisn")
            params["nisn"] = nisn.strip() or None
        if preferred_name is not None:
            pname = preferred_name.strip()
            if len(pname) > 100:
                raise GraphQLError(
                    "preferred_name maksimal 100 karakter", extensions={"code": "BAD_REQUEST"})
            sets.append("preferred_name = :pname")
            params["pname"] = pname or None
        if not sets:
            return True
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rowcount = await people_repo.execute_update_student(conn, sets, params)
            await conn.commit()
            if rowcount == 0:
                raise GraphQLError("siswa tidak ditemukan", extensions={"code": "NOT_FOUND"})
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="student.update", actor_user_id=access.user_id,
                     organization_id=access.organization_id, entity_type="students",
                     entity_id=uuid.UUID(str(student_id)),
                     after={"full_name": full_name, "nisn": nisn, "preferred_name": preferred_name})
        return True


    @strawberry.mutation
    async def delete_student(self, info: "strawberry.Info", student_id: strawberry.ID, force: bool = False) -> bool:
        """US-10 AC6/7: soft-delete (restore 30 hari via deleted_at). Blokir bila ada tagihan
        unpaid kecuali force=true (konfirmasi eksplisit dari UI)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_DELETE)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            if not force:
                unpaid = await people_repo.has_unpaid_student_bills(conn, str(student_id))
                if unpaid:
                    raise GraphQLError(
                        "siswa punya tagihan belum lunas — lunasi/void dulu atau ulangi dengan konfirmasi",
                        extensions={"code": "PRECONDITION_FAILED"},
                    )
            rowcount = await people_repo.soft_delete_student(conn, str(student_id), str(access.organization_id))
            await conn.commit()
            if rowcount == 0:
                raise GraphQLError("siswa tidak ditemukan", extensions={"code": "NOT_FOUND"})
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="student.delete", actor_user_id=access.user_id,
                     organization_id=access.organization_id, entity_type="students",
                     entity_id=uuid.UUID(str(student_id)), after={"deleted": True, "force": force})
        return True


    @strawberry.mutation
    async def create_teacher(
        self, info: "strawberry.Info", user_id: strawberry.ID, nip: str | None = None
    ) -> strawberry.ID:
        """US-15: tautkan user → profil teachers (histori nilai tetap via user_id)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.TEACHER_MANAGE)
        engine = ctx.db
        tid = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            u = await people_repo.fetch_user_organization_row(conn, str(user_id))
            if u is None or str(u["organization_id"]) != str(access.organization_id):
                raise GraphQLError("user tidak ditemukan", extensions={"code": "NOT_FOUND"})
            dup = await people_repo.teacher_exists_by_user(conn, str(access.organization_id), str(user_id))
            if dup:
                raise GraphQLError("user sudah terdaftar sebagai guru", extensions={"code": "CONFLICT"})
            if nip and nip.strip():
                dup_nip = await people_repo.teacher_exists_by_nip(conn, str(access.organization_id), nip.strip())
                if dup_nip:
                    raise GraphQLError("NIP sudah dipakai", extensions={"code": "CONFLICT"})
            await people_repo.insert_teacher(
                conn, tid, str(access.organization_id), str(user_id), nip.strip() if nip and nip.strip() else None,
            )
            await conn.commit()
        return strawberry.ID(str(tid))


    @strawberry.mutation
    async def preview_student_import(
        self, info: "strawberry.Info", csv_text: str, academic_year_id: strawberry.ID | None = None,
    ) -> ImportPreviewResult:
        """US-11/12: dry-run — parse + mapping + validasi, TANPA tulis DB (kecuali cek NIS)."""
        from app.domains.tenant.services import import_engine as _ie

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        if len(csv_text or "") > 2_000_000:
            raise GraphQLError("file terlalu besar (maks ~2MB teks)", extensions={"code": "BAD_REQUEST"})
        engine = ctx.db
        existing: set[str] = set()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_existing_student_nis(conn, str(access.organization_id))
            existing = {str(r["nis"]).upper() for r in rows}
        report = _ie.dry_run(csv_text, existing_nis=existing)
        if academic_year_id:
            pass  # konteks TA dipakai saat confirm; preview tetap validasi baris murni
        return ImportPreviewResult(
            total=report.total, valid=report.valid,
            errors=[ImportPreviewRowType(row=e.row, ok=False, reasons=e.reasons) for e in report.errors],
            missing_columns=report.missing_columns, unmapped=report.unmapped,
            valid_rows_json=json.dumps(report.valid_rows, ensure_ascii=False),
        )


    @strawberry.mutation
    async def preview_student_import_file(
        self, info: "strawberry.Info", file_base64: str, filename: str = "",
    ) -> ImportPreviewResult:
        """Dry-run import dari file .xlsx (base64) — hasil sama dengan previewStudentImport CSV."""
        from app.domains.tenant.services import import_engine as _ie

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        import base64 as _b64

        try:
            raw = _b64.b64decode(file_base64 or "", validate=True)
        except Exception as exc:
            raise GraphQLError("file tidak valid (base64 rusak)", extensions={"code": "BAD_REQUEST"}) from exc
        if not raw or len(raw) > 5_000_000:
            raise GraphQLError("file kosong atau terlalu besar (maks 5 MB)", extensions={"code": "BAD_REQUEST"})
        if not (filename or "").lower().endswith((".xlsx", ".xlsm", ".zip")) and not raw.startswith(b"PK\x03\x04"):
            raise GraphQLError("hanya file .xlsx/.zip yang didukung di jalur ini", extensions={"code": "BAD_REQUEST"})
        try:
            csv_text = (
                _ie.zip_first_spreadsheet_csv(raw)
                if (filename or "").lower().endswith(".zip")
                else _ie.xlsx_to_csv_text(raw)
            )
        except Exception as exc:
            raise GraphQLError("file Excel tidak dapat dibaca", extensions={"code": "BAD_REQUEST"}) from exc
        if len(csv_text) > 2_000_000:
            raise GraphQLError("file terlalu besar (maks ~2MB teks)", extensions={"code": "BAD_REQUEST"})
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await people_repo.fetch_existing_student_nis(conn, str(access.organization_id))
            existing = {str(r["nis"]).upper() for r in rows}
        report = _ie.dry_run(csv_text, existing_nis=existing)
        return ImportPreviewResult(
            total=report.total, valid=report.valid,
            errors=[ImportPreviewRowType(row=e.row, ok=False, reasons=e.reasons) for e in report.errors],
            missing_columns=report.missing_columns, unmapped=report.unmapped,
            valid_rows_json=json.dumps(report.valid_rows, ensure_ascii=False),
        )

    @strawberry.mutation
    async def confirm_student_import(
        self, info: "strawberry.Info", rows: list[StudentImportRowInput],
        school_id: strawberry.ID, academic_year_id: strawberry.ID,
        duplicate_mode: str = "skip", filename: str | None = None,
    ) -> ImportConfirmResult:
        """US-11: confirm atomik — validasi ulang penuh dulu; ada 1 baris error → 0 ditulis.
        duplicate_mode: skip (default) | update | fail."""

        from app.domains.tenant.services import import_engine as _ie

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.STUDENT_CREATE)
        if duplicate_mode not in ("skip", "update", "fail"):
            raise GraphQLError("duplicate_mode harus skip|update|fail", extensions={"code": "BAD_REQUEST"})
        if uuid.UUID(str(school_id)) not in access.accessible_schools:
            raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        if len(rows) > 10_000:
            raise GraphQLError("maks 10.000 baris", extensions={"code": "BAD_REQUEST"})
        if not rows:
            raise GraphQLError("tidak ada baris", extensions={"code": "BAD_REQUEST"})

        engine = ctx.db
        # validasi ulang server-side (jangan percaya preview client)
        seen: set[str] = set()
        errs: list[ImportPreviewRowType] = []
        normed: list[dict[str, Any]] = []
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            ay = await people_repo.fetch_academic_year_school_row(conn, str(academic_year_id))
            if ay is None or uuid.UUID(str(ay["school_id"])) not in access.accessible_schools:
                raise GraphQLError("tahun ajaran tidak ditemukan/out-of-scope", extensions={"code": "NOT_FOUND"})
            existing_rows = await people_repo.fetch_existing_student_nis(conn, str(access.organization_id))
            existing = {str(r["nis"]).upper() for r in existing_rows}
            class_rows = await people_repo.fetch_classes_for_year(conn, str(school_id), str(academic_year_id))
            class_map = {str(r["lower"]): str(r["id"]) for r in class_rows}

        for i, r in enumerate(rows, start=2):
            rec: dict[str, Any] = {"nis": (r.nis or "").strip(), "full_name": (r.full_name or "").strip(),
                   "gender": (r.gender or "").strip(), "birth_date": (r.birth_date or "").strip(),
                   "birth_place": (r.birth_place or "").strip(), "address": (r.address or "").strip(),
                   "class_name": (r.class_name or "").strip(), "guardian_name": (r.guardian_name or "").strip(),
                   "guardian_phone": (r.guardian_phone or "").strip(),
                   "guardian_relationship": (r.guardian_relationship or "").strip()}
            reasons = _ie.validate_row(rec, seen, existing_nis=None)
            if rec["nis"] and rec["nis"].upper() in seen:
                pass  # sudah dilaporkan validate_row sebagai duplikat file
            seen.add(rec["nis"].upper())
            key = rec["nis"].upper()
            is_dup_db = key in existing
            if is_dup_db:
                if duplicate_mode == "fail":
                    reasons.append(f"NIS {rec['nis']} sudah terdaftar")
                elif duplicate_mode == "skip":
                    continue  # lewati diam-diam, hitung skipped nanti
            if rec["gender"]:
                try:
                    rec["gender"] = _ie.normalize_gender(rec["gender"])
                except ValueError:
                    pass  # sudah dilaporkan
            bd = None
            if rec["birth_date"]:
                try:
                    bd = _ie.parse_birth_date(rec["birth_date"])
                except ValueError:
                    pass
            rec["_birth_date"] = bd
            if rec["class_name"] and rec["class_name"].lower() not in class_map:
                reasons.append(f"kelas '{rec['class_name']}' tidak ada di tahun ajaran ini")
            if reasons:
                errs.append(ImportPreviewRowType(row=i, ok=False, reasons=reasons))
            else:
                rec["_dup_db"] = is_dup_db
                normed.append(rec)
        if errs:
            return ImportConfirmResult(created=0, updated=0, skipped=0, errors=errs)

        created = updated = skipped = 0
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            for rec in normed:
                key = rec["nis"].upper()
                if rec["_dup_db"]:
                    if duplicate_mode == "skip":
                        skipped += 1
                        continue
                    # update: perbarui biodata (historis nilai/tagihan tetap milik student_id)
                    await people_repo.update_student_on_import(
                        conn, str(access.organization_id), str(school_id), rec["nis"],
                        rec["full_name"], rec["gender"] or None, rec["_birth_date"],
                        rec["birth_place"] or None, rec["address"] or None,
                    )
                    updated += 1
                    continue
                sid = uuid.uuid4()
                await people_repo.insert_student_on_import(
                    conn, sid, str(access.organization_id), str(school_id),
                    rec["nis"], rec["full_name"], rec["gender"] or None,
                    rec["_birth_date"], rec["birth_place"] or None, rec["address"] or None,
                )
                if rec["class_name"]:
                    cid = class_map.get(rec["class_name"].lower())
                    if cid:
                        await people_repo.insert_enrollment_on_import(
                            conn, str(school_id), sid, cid, str(academic_year_id),
                        )
                if rec["guardian_name"]:
                    gid = uuid.uuid4()
                    await people_repo.insert_guardian_on_import(
                        conn, gid, str(access.organization_id), rec["guardian_name"],
                        rec["guardian_phone"] or None, rec["guardian_relationship"] or None,
                    )
                    await people_repo.insert_student_guardian_on_import(
                        conn, str(access.organization_id), sid, gid,
                    )
                created += 1
            await people_repo.insert_import_job(
                conn, str(access.organization_id), str(school_id),
                str(academic_year_id), filename, len(rows),
                created, updated, skipped, duplicate_mode, str(access.user_id),
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="student.import", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(school_id)),
                     entity_type="students",
                     after={"created": created, "updated": updated, "skipped": skipped, "mode": duplicate_mode})
        return ImportConfirmResult(created=created, updated=updated, skipped=skipped, errors=[])
