from __future__ import annotations

import json
import uuid
from datetime import datetime, timezone
from decimal import Decimal
from typing import Any

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.academics import (
    GradeEntry,
    build_report_card_payload,
)
from app.domains.tenant.services.scope import pinned_session
from app.features.assessments.api.types import (  # noqa: F401
    AssessmentType,
    GradeEntryInput,  # noqa: F401
    GradeType,
    ReportCardType,  # noqa: F401
)
from app.features.assessments.infrastructure.repository import (
    count_subject_remedials,
    fetch_academic_year_name,
    fetch_assessment_parent,
    fetch_assessment_school_and_max_score,
    fetch_assessments,
    fetch_child_student_ids,
    fetch_class_school_id,
    fetch_export_classes,
    fetch_export_students,
    fetch_grades,
    fetch_guardian_student_link,
    fetch_guardian_user_ids,
    fetch_peer_grade_averages,
    fetch_remedial_exists,
    fetch_report_card_full,
    fetch_report_card_status_row,
    fetch_report_cards,
    fetch_student_attendance_counts,
    fetch_student_bills_summary,
    fetch_student_by_id,
    fetch_student_by_user_id,
    fetch_student_class_id,
    fetch_student_grade_averages,
    fetch_student_grade_rows,
    fetch_student_name,
    fetch_student_ownership,
    fetch_student_user_id,
    fetch_subjects_total_for_student,
    insert_assessment,
    insert_grade_notification,
    insert_remedial_assessment,
    insert_report_card,
    publish_report_card_row,
    upsert_grade,
)
from app.features.communications.api.helpers import _is_org_admin
from app.gateway.adapters import AcademicServiceGateway
from app.gateway.config import domain_enabled
from app.shared.context import TenantContext
from app.shared.errors import AppError
from app.shared.graphql_ids import gid, gid_opt


def _gw_headers(ctx: Any) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _gw_report_card(r: dict[str, Any]) -> ReportCardType:
    return ReportCardType(
        id=strawberry.ID(str(r["id"])),
        student_id=strawberry.ID(str(r["student_id"])),
        academic_year_id=strawberry.ID(str(r["academic_year_id"])),
        status=str(r.get("status") or ""),
        final_average=float(r["final_average"]) if r.get("final_average") is not None else None,
        payload_json=str(r.get("payload_json") or "{}"),
        published_at=r.get("published_at") or None,
    )


def _gw_assessment(r: dict[str, Any]) -> AssessmentType:
    return AssessmentType(
        id=gid(r["id"]),
        class_id=gid(r["class_id"]),
        subject_id=gid_opt(r.get("subject_id")) if r.get("subject_id") else None,
        title=str(r.get("title") or ""),
        assessment_type=str(r.get("assessment_type") or ""),
        category=str(r.get("category") or "daily"),
        max_score=float(r.get("max_score") or 100.0),
        academic_year_id=gid_opt(r.get("academic_year_id")) if r.get("academic_year_id") else None,
    )


def _gw_grade(r: dict[str, Any]) -> GradeType:
    return GradeType(
        id=gid(r["id"]),
        assessment_id=gid(r["assessment_id"]),
        student_id=gid(r["student_id"]),
        score=float(r.get("score") or 0.0),
        comment=r.get("comment") or None,
    )


@strawberry.type
class AssessmentsQuery:
    @strawberry.field
    async def report_cards(
        self,
        info: strawberry.Info,
        student_id: strawberry.ID | None = None,
        academic_year_id: strawberry.ID | None = None,
    ) -> list[ReportCardType]:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().report_cards(
                    token=ctx._token() or "",
                    student_id=str(student_id) if student_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_report_card(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            # Batasan per siswa: student hanya rapornya sendiri; parent hanya
            # rapor anak tertaut. Staf (org/principal/teacher) tanpa batasan.
            roles = set(access.roles)
            staffish = _is_org_admin(access) or bool(roles & {"principal", "teacher"})
            allowed_ids: list[str] | None = None
            if not staffish:
                if student_id:
                    allowed = False
                    if "student" in roles:
                        own = await fetch_student_ownership(conn, str(student_id), str(access.user_id))
                        allowed = own is not None
                    if not allowed:
                        link = await fetch_guardian_student_link(conn, str(student_id), str(access.user_id))
                        allowed = link is not None
                    if not allowed:
                        raise GraphQLError("tidak boleh melihat rapor siswa ini", extensions={"code": "PERMISSION_DENIED"})
                    allowed_ids = [str(student_id)]
                elif "student" in roles:
                    own_row = await fetch_student_by_user_id(conn, str(access.user_id))
                    allowed_ids = [str(own_row[0])] if own_row else ["__none__"]
                elif "parent" in roles:
                    child_rows = await fetch_child_student_ids(conn, str(access.user_id))
                    allowed_ids = [str(r[0]) for r in child_rows] or ["__none__"]
            if allowed_ids is None:
                rows = await fetch_report_cards(
                    conn,
                    student_id=str(student_id) if student_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                )
            else:
                rows = []
                for sid in allowed_ids:
                    rows.extend(await fetch_report_cards(
                        conn,
                        student_id=sid,
                        academic_year_id=str(academic_year_id) if academic_year_id else None,
                    ))
        return [
            ReportCardType(
                id=strawberry.ID(str(r[0])),
                student_id=strawberry.ID(str(r[1])),
                academic_year_id=strawberry.ID(str(r[2])),
                status=r[3],
                final_average=float(r[4]) if r[4] is not None else None,
                payload_json=r[5],
                published_at=r[6].isoformat() if r[6] else None,
            )
            for r in rows
        ]
    @strawberry.field
    async def student_analytics(self, info: strawberry.Info, student_id: strawberry.ID | None = None) -> str:
        """Data chart dashboard education (siswa: diri sendiri; ortu: anak terpilih)."""
        import json as _json

        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("academic") and ctx._token() and student_id:
            try:
                return await AcademicServiceGateway().student_analytics(
                    token=ctx._token() or "", student_id=str(student_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            target = None
            if student_id:
                target = await fetch_student_by_id(conn, str(student_id))
                if target is None:
                    raise GraphQLError("siswa tidak ditemukan", extensions={"code": "NOT_FOUND"})
                allowed = False
                if _is_org_admin(access) or "principal" in access.roles:
                    allowed = True
                elif "student" in access.roles:
                    own = await fetch_student_ownership(conn, str(student_id), str(access.user_id))
                    allowed = own is not None
                if not allowed:
                    link = await fetch_guardian_student_link(conn, str(student_id), str(access.user_id))
                    allowed = link is not None
                if not allowed:
                    raise GraphQLError("tidak boleh melihat data siswa ini", extensions={"code": "PERMISSION_DENIED"})
            else:
                target = await fetch_student_by_user_id(conn, str(access.user_id))
                if target is None:
                    return _json.dumps({"student": None, "attendance": {}, "grades": [], "bills": {}})
            sid = str(target[0])
            att_rows = await fetch_student_attendance_counts(conn, sid)
            att = {k: int(v) for k, v in att_rows}
            grade_rows = await fetch_student_grade_averages(conn, sid)
            bill_row = await fetch_student_bills_summary(conn, sid)
        return _json.dumps({
            "student": {"id": sid, "fullName": target[1], "nis": target[2]},
            "attendance": {
                "hadir": att.get("hadir", 0), "terlambat": att.get("terlambat", 0),
                "sakit": att.get("sakit", 0), "izin": att.get("izin", 0), "alpa": att.get("alpa", 0),
            },
            "grades": [{"label": r[0], "value": float(r[1]) if r[1] is not None else 0} for r in grade_rows],
            "bills": {
                "paid": int(bill_row[1] or 0) if bill_row else 0,
                "unpaid": int(bill_row[2] or 0) if bill_row else 0,
                "outstanding": int(bill_row[0] or 0) if bill_row else 0,
            },
        }, ensure_ascii=False)
    @strawberry.field
    async def export_school_data(self, info: strawberry.Info, school_id: strawberry.ID) -> str:
        """Export school dataset as structured JSON (plans/10 §10.6)."""
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SCHOOL_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().export_school_data(
                    token=ctx._token() or "", school_id=str(school_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            students = await fetch_export_students(conn, str(school_id))
            classes = await fetch_export_classes(conn, str(school_id))
        return json.dumps(
            {
                "exported_at": datetime.now(timezone.utc).isoformat(),
                "school_id": str(school_id),
                "students": [dict(r) for r in students],
                "classes": [dict(r) for r in classes],
            },
            ensure_ascii=False,
        )


    @strawberry.field
    async def assessments(self, info: "strawberry.Info", class_id: strawberry.ID | None = None,
                          academic_year_id: strawberry.ID | None = None) -> list[AssessmentType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().assessments(
                    token=ctx._token() or "",
                    class_id=str(class_id) if class_id else None,
                    academic_year_id=str(academic_year_id) if academic_year_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_assessment(r) for r in rows_gw]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await fetch_assessments(conn, class_id=str(class_id) if class_id else None,
                                           academic_year_id=str(academic_year_id) if academic_year_id else None)
        return [AssessmentType(id=gid(r[0]), class_id=gid(r[1]),
                subject_id=gid_opt(r[2]) if r[2] else None, title=r[3], assessment_type=r[4],
                category=str(r[5] or "daily"), max_score=float(r[6] or 100.0),
                academic_year_id=gid_opt(r[7]) if len(r) > 7 and r[7] else None) for r in rows]
    @strawberry.field
    async def grades(self, info: "strawberry.Info", assessment_id: strawberry.ID) -> list[GradeType]:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                rows_gw = await AcademicServiceGateway().grades(
                    token=ctx._token() or "", assessment_id=str(assessment_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_grade(r) for r in rows_gw]
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            rows = await fetch_grades(conn, str(assessment_id))
        return [GradeType(id=gid(r[0]), assessment_id=gid(r[1]),
                student_id=gid(r[2]), score=float(r[3]), comment=r[4]) for r in rows]

@strawberry.type
class AssessmentsMutation:
    @strawberry.mutation
    async def generate_report_card(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID,
        student_id: strawberry.ID,
        academic_year_id: strawberry.ID,
        passing_grade: float | None = None,
    ) -> ReportCardType:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                rc_gw = await AcademicServiceGateway().generate_report_card(
                    token=ctx._token() or "", school_id=str(school_id),
                    student_id=str(student_id), academic_year_id=str(academic_year_id),
                    passing_grade=passing_grade, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_report_card(rc_gw)
        if passing_grade is None:
            # plans/17: KKM dari config, bukan hardcoded 75
            try:
                from app.services.config import ConfigContext as _CCtx
                from app.services.config import make_service as _mk
                from app.services.config_repo import SqlConfigRepo as _Repo

                _svc = _mk(_Repo(ctx.db))
                passing_grade = float(await _svc.resolve(
                    _CCtx(organization_id=str(access.organization_id)), "assessment.default_passing_grade"))
            except Exception:
                passing_grade = 70.0
        try:
            from app.services.config import ConfigContext as _WCtx
            from app.services.config import make_service as _wmk
            from app.services.config_repo import SqlConfigRepo as _WRepo

            _wsvc = _wmk(_WRepo(ctx.db))
            _wctx = _WCtx(organization_id=str(access.organization_id))
            weights = {
                "daily": Decimal(str(await _wsvc.resolve(_wctx, "assessment.weight_daily"))),
                "midterm": Decimal(str(await _wsvc.resolve(_wctx, "assessment.weight_midterm"))),
                "final": Decimal(str(await _wsvc.resolve(_wctx, "assessment.weight_final"))),
            }
            completeness_min = float(await _wsvc.resolve(_wctx, "assessment.completeness_min"))
        except Exception:
            from decimal import Decimal as _D

            weights = {"daily": _D("0.4"), "midterm": _D("0.3"), "final": _D("0.3")}
            completeness_min = 0.5
        rc_id = uuid.uuid4()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            st = await fetch_student_name(conn, str(student_id))
            ay = await fetch_academic_year_name(conn, str(academic_year_id))
            g_rows = await fetch_student_grade_rows(conn, str(student_id))
            entries = [
                GradeEntry(
                    subject_id=r[0] or "general",
                    subject_name=r[1],
                    category=r[2],
                    score=Decimal(str(r[3])),
                )
                for r in g_rows
            ]
            overall, payload = build_report_card_payload(
                student_id=str(student_id),
                student_name=st[0] if st else "Siswa",
                academic_year_label=ay[0] if ay else "",
                grades=entries,
                weights=weights,
                default_passing_grade=Decimal(str(passing_grade)),
            )
            # US-23 AC2: completeness < min → final null, report BLOCKED (banner + guardian notified)
            subjects_total = await fetch_subjects_total_for_student(
                conn, str(student_id), str(academic_year_id))
            coverage = (len(payload.get("subjects", [])) / int(subjects_total)) if subjects_total else 1.0
            blocked = coverage < completeness_min or not entries
            status = "blocked" if blocked else "draft"
            # US-23 AC5: class rank (peer comparison by average score in same class)
            rank = None
            class_size = None
            try:
                eclass = await fetch_student_class_id(conn, str(student_id), str(academic_year_id))
                if eclass:
                    peers = await fetch_peer_grade_averages(conn, str(eclass))
                    if peers:
                        avgs = sorted(((str(r[0]), float(r[1])) for r in peers), key=lambda x: -x[1])
                        class_size = len(avgs)
                        mine = next((v for sid, v in avgs if sid == str(student_id)), None)
                        if mine is not None:
                            rank = 1 + sum(1 for _, v in avgs if v > mine)
            except Exception:
                rank, class_size = None, None
            await insert_report_card(
                conn,
                report_card_id=rc_id,
                school_id=str(school_id),
                student_id=str(student_id),
                academic_year_id=str(academic_year_id),
                status=status,
                final_average=None if blocked else float(overall),
                payload_json=json.dumps({**payload, "coverage": coverage, "blocked": blocked,
                                         "rank": rank, "class_size": class_size}),
            )
            await conn.commit()
        return ReportCardType(
            id=strawberry.ID(str(rc_id)),
            student_id=student_id,
            academic_year_id=academic_year_id,
            status=status,
            final_average=None if blocked else float(overall),
            payload_json=json.dumps({**payload, "coverage": coverage, "blocked": blocked,
                                     "rank": rank, "class_size": class_size}),
            published_at=None,
        )
    @strawberry.mutation
    async def publish_report_card(
        self, info: strawberry.Info, report_card_id: strawberry.ID
    ) -> ReportCardType:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                rc_gw = await AcademicServiceGateway().publish_report_card(
                    token=ctx._token() or "", report_card_id=str(report_card_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_report_card(rc_gw)
        now = datetime.now(timezone.utc)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cur = await fetch_report_card_status_row(conn, str(report_card_id))
            if cur is None:
                raise GraphQLError("report not found", extensions={"code": "NOT_FOUND"})
            if cur[0] == "blocked":
                raise GraphQLError(
                    "report blocked: grade completeness below minimum — complete grades first",
                    extensions={"code": "PRECONDITION_FAILED"},
                )
            if cur[0] == "published":
                raise GraphQLError("already published (immutable) — reopen first", extensions={"code": "CONFLICT"})
            row = await publish_report_card_row(conn, str(report_card_id), now, str(access.user_id))
            # notify student + guardians (US-51 matrix: grade published)
            try:
                recipients = await fetch_student_user_id(conn, str(cur[1]))
                gusers = await fetch_guardian_user_ids(conn, str(cur[1]))
                seen = set()
                for (uid,) in list(recipients) + list(gusers):
                    if not uid or str(uid) in seen:
                        continue
                    seen.add(str(uid))
                    await insert_grade_notification(
                        conn,
                        notification_id=str(uuid.uuid4()),
                        organization_id=str(access.organization_id),
                        school_id=str(cur[2]),
                        user_id=str(uid),
                        link=f"/reports/{report_card_id}",
                    )
            except Exception:
                pass  # best-effort notifications
            await conn.commit()
        return ReportCardType(
            id=strawberry.ID(str(row[0])),
            student_id=strawberry.ID(str(row[1])),
            academic_year_id=strawberry.ID(str(row[2])),
            status=row[3],
            final_average=float(row[4]) if row[4] is not None else None,
            payload_json=row[5],
            published_at=row[6].isoformat() if row[6] else None,
        )
    @strawberry.mutation
    async def generate_report_card_pdf(
        self, info: strawberry.Info, report_card_id: strawberry.ID
    ) -> str:
        """Render PDF rapor dari payload tersimpan (job render di thread terpisah) → URL media."""
        import asyncio as _asyncio
        import json as _json

        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_READ)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().generate_report_card_pdf(
                    token=ctx._token() or "", report_card_id=str(report_card_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await fetch_report_card_full(conn, str(report_card_id))
        if row is None:
            raise GraphQLError("report not found", extensions={"code": "NOT_FOUND"})
        if uuid.UUID(str(row["school_id"])) not in access.accessible_schools:
            raise GraphQLError("report not found", extensions={"code": "NOT_FOUND"})
        payload = _json.loads(row["payload"]) if isinstance(row["payload"], str) else (row["payload"] or {})
        from app.services.report_pdf import render_report_card_pdf

        pdf_bytes = await _asyncio.to_thread(
            render_report_card_pdf,
            school_name=str(row["school_name"]),
            student_name=str(row["student_name"]),
            academic_year_label=str(row["ay_name"]),
            payload=payload,
        )
        from app.services.storage import get_storage

        key = f"reports/{row['id']}.pdf"
        await _asyncio.to_thread(
            lambda: get_storage().put_bytes(key, pdf_bytes, "application/pdf", "public, max-age=86400")
        )
        from app.core.config import settings as _settings

        base = (_settings().public_base_url or "http://localhost:8100").rstrip("/")
        return f"{base}/media/object/{key}"

    @strawberry.mutation
    async def create_assessment(
        self, info: "strawberry.Info", class_id: strawberry.ID, title: str,
        subject_id: strawberry.ID | None = None, assessment_type: str = "uh",
        assessment_date: str | None = None, category: str | None = None,
        max_score: float = 100.0,
    ) -> AssessmentType:
        """US-22: assessment header. category daily|midterm|final|remedial (default daily)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_assessment(
                    token=ctx._token() or "", class_id=str(class_id), title=title,
                    subject_id=str(subject_id) if subject_id else None,
                    assessment_type=assessment_type, assessment_date=assessment_date,
                    category=category, max_score=max_score,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_assessment(created_gw)
        if not title.strip():
            raise GraphQLError("title required", extensions={"code": "BAD_REQUEST"})
        cat = (category or "daily").strip().lower()
        if cat not in ("daily", "midterm", "final", "remedial"):
            raise GraphQLError("category must be daily|midterm|final|remedial", extensions={"code": "BAD_REQUEST"})
        if max_score <= 0 or max_score > 1000:
            raise GraphQLError("max_score 1–1000", extensions={"code": "BAD_REQUEST"})
        engine = ctx.db
        aid = uuid.uuid4()
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            cls = await fetch_class_school_id(conn, str(class_id))
            if cls is None or uuid.UUID(str(cls[0])) not in access.accessible_schools:
                raise GraphQLError("class not found/out of scope", extensions={"code": "NOT_FOUND"})
            await insert_assessment(
                conn,
                assessment_id=aid,
                class_id=str(class_id),
                subject_id=str(subject_id) if subject_id else None,
                title=title.strip(),
                assessment_type=assessment_type,
                assessment_date=assessment_date,
                created_by=str(access.user_id),
                category=cat,
                max_score=max_score,
            )
            await conn.commit()
        return AssessmentType(id=gid(aid), class_id=gid(class_id),
                              subject_id=gid_opt(subject_id) if subject_id else None,
                              title=title.strip(), assessment_type=assessment_type,
                              category=cat, max_score=float(max_score))
    @strawberry.mutation
    async def create_remedial(
        self, info: "strawberry.Info", assessment_id: strawberry.ID, title: str | None = None,
    ) -> AssessmentType:
        """US-24: remedial — max 1 per assessment; max N per subject (config, default 2)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.ASSESSMENT_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                created_gw = await AcademicServiceGateway().create_remedial(
                    token=ctx._token() or "", assessment_id=str(assessment_id),
                    title=title, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_assessment(created_gw)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            parent = await fetch_assessment_parent(conn, str(assessment_id))
            if parent is None or uuid.UUID(str(parent[0])) not in access.accessible_schools:
                raise GraphQLError("assessment not found/out of scope", extensions={"code": "NOT_FOUND"})
            if str(parent[3]) == "remedial":
                raise GraphQLError("cannot remediate a remedial", extensions={"code": "PRECONDITION_FAILED"})
            dup = await fetch_remedial_exists(conn, str(assessment_id))
            if dup:
                raise GraphQLError(
                    "remedial already exists for this assessment (max 1)", extensions={"code": "CONFLICT"})
            try:
                from app.services.config import ConfigContext as _CCtx
                from app.services.config import make_service as _mk
                from app.services.config_repo import SqlConfigRepo as _Repo

                _svc = _mk(_Repo(engine))
                max_n = int(await _svc.resolve(
                    _CCtx(organization_id=str(access.organization_id)), "assessment.max_remedial_per_subject"))
            except Exception:
                max_n = 2
            if parent[2] is not None:
                n = await count_subject_remedials(conn, str(parent[1]), str(parent[2]))
                if int(n) >= max_n:
                    raise GraphQLError(
                        f"subject remedial quota reached ({max_n}) — needs admin approval",
                        extensions={"code": "PRECONDITION_FAILED"})
            rid = uuid.uuid4()
            rtitle = (title or f"Remedial — {parent[5]}").strip()
            await insert_remedial_assessment(
                conn,
                remedial_id=rid,
                school_id=str(parent[0]),
                class_id=str(parent[1]),
                subject_id=str(parent[2]),
                title=rtitle,
                created_by=str(access.user_id),
                max_score=parent[4],
                parent_assessment_id=str(assessment_id),
            )
            await conn.commit()
        return AssessmentType(id=gid(rid), class_id=gid(parent[1]),
                              subject_id=gid_opt(parent[2]) if parent[2] else None,
                              title=rtitle, assessment_type="remedial",
                              category="remedial", max_score=float(parent[4]))
    @strawberry.mutation
    async def record_grades(
        self, info: "strawberry.Info", assessment_id: strawberry.ID,
        entries: list[GradeEntryInput],
    ) -> int:
        """US-22: bulk input — explicit save; validates 0..max_score; rounds to 1 decimal."""
        from decimal import ROUND_HALF_UP as _RH
        from decimal import Decimal as _Dec

        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().record_grades(
                    token=ctx._token() or "", assessment_id=str(assessment_id),
                    entries=[
                        {
                            "student_id": str(e.student_id),
                            "score": e.score,
                            "comment": e.comment or "",
                        }
                        for e in entries
                    ],
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        if len(entries) > 500:
            raise GraphQLError("max 500 rows per save", extensions={"code": "BAD_REQUEST"})
        engine = ctx.db
        n = 0
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            a = await fetch_assessment_school_and_max_score(conn, str(assessment_id))
            if a is None or uuid.UUID(str(a[0])) not in access.accessible_schools:
                raise GraphQLError("assessment not found/out of scope", extensions={"code": "NOT_FOUND"})
            cap = float(a[1] or 100.0)
            for e in entries:
                if e.score < 0 or e.score > cap:
                    raise GraphQLError(
                        f"score out of range 0–{cap:g} ({e.student_id})", extensions={"code": "BAD_REQUEST"})
                rounded = float((_Dec(str(e.score)).quantize(_Dec("0.1"), rounding=_RH)))
                await upsert_grade(
                    conn,
                    grade_id=uuid.uuid4(),
                    assessment_id=str(assessment_id),
                    student_id=str(e.student_id),
                    score=rounded,
                    comment=e.comment,
                    graded_by=str(access.user_id),
                )
                n += 1
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="grade.bulk_save", actor_user_id=access.user_id,
                     organization_id=access.organization_id, entity_type="assessments",
                     entity_id=uuid.UUID(str(assessment_id)), after={"saved": n})
        return n
    @strawberry.mutation
    async def record_grade(
        self, info: "strawberry.Info", assessment_id: strawberry.ID,
        student_id: strawberry.ID, score: float, comment: str | None = None,
    ) -> bool:
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.GRADE_WRITE)
        if domain_enabled("academic") and ctx._token():
            try:
                return await AcademicServiceGateway().record_grade(
                    token=ctx._token() or "", assessment_id=str(assessment_id),
                    student_id=str(student_id), score=score, comment=comment,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            a = await fetch_assessment_school_and_max_score(conn, str(assessment_id))
            if a is None or uuid.UUID(str(a[0])) not in access.accessible_schools:
                raise GraphQLError("assessment not found/out of scope", extensions={"code": "NOT_FOUND"})
            cap = float(a[1] or 100.0)
            if score < 0 or score > cap:
                raise GraphQLError(
                    f"score out of range 0–{cap:g}", extensions={"code": "BAD_REQUEST"})
            from decimal import ROUND_HALF_UP as _RH
            from decimal import Decimal as _Dec

            rounded = float((_Dec(str(score)).quantize(_Dec("0.1"), rounding=_RH)))
            await upsert_grade(
                conn,
                grade_id=uuid.uuid4(),
                assessment_id=str(assessment_id),
                student_id=str(student_id),
                score=rounded,
                comment=comment,
                graded_by=str(access.user_id),
            )
            await conn.commit()
        return True
