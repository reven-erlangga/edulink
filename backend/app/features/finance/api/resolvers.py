from __future__ import annotations

import uuid
from datetime import date, datetime, timezone
from typing import Any

import strawberry
from graphql import GraphQLError

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.finance import allocate_payment, compute_bill_status
from app.domains.tenant.services.scope import pinned_session
from app.features.communications.api.helpers import _is_org_admin  # noqa: F401
from app.features.finance.api.types import (  # noqa: F401
    BillTypeGql,
    BulkBillPreviewGql,
    BulkBillResultGql,
    BulkBillSampleGql,
    EducationBillGql,
    FinanceSummaryGql,
    PaymentGatewaySettingsGql,
    PaymentGql,
    PaymentLinkGql,
    PaymentTestResultGql,
    StudentBillGql,
)
from app.features.finance.infrastructure import repository as finance_repo
from app.gateway.adapters import FinanceServiceGateway
from app.gateway.config import domain_enabled
from app.shared.context import TenantContext
from app.shared.errors import AppError


def _gw_headers(ctx: Any) -> dict[str, str]:
    return dict(getattr(ctx.request, "headers", {}) or {})


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _gw_bill_type(r: dict[str, Any]) -> BillTypeGql:
    return BillTypeGql(
        id=strawberry.ID(str(r["id"])),
        school_id=strawberry.ID(str(r["school_id"])),
        code=str(r.get("code") or ""),
        name=str(r.get("name") or ""),
        default_amount=int(r.get("default_amount") or 0),
        frequency=str(r.get("frequency") or "monthly"),
        is_active=bool(r.get("is_active")),
    )


def _gw_student_bill(r: dict[str, Any]) -> StudentBillGql:
    return StudentBillGql(
        id=strawberry.ID(str(r["id"])),
        school_id=strawberry.ID(str(r["school_id"])),
        student_id=strawberry.ID(str(r["student_id"])),
        bill_type_id=strawberry.ID(str(r["bill_type_id"])),
        title=str(r.get("title") or ""),
        amount=int(r.get("amount") or 0),
        discount_amount=int(r.get("discount_amount") or 0),
        credit_applied=int(r.get("credit_applied") or 0),
        paid_amount=int(r.get("paid_amount") or 0),
        due_date=str(r.get("due_date") or ""),
        period_month=r.get("period_month") or None,
        status=str(r.get("status") or ""),
        void_reason=r.get("void_reason") or None,
    )


def _gw_payment(r: dict[str, Any]) -> PaymentGql:
    paid_at = r.get("paid_at") or r.get("verified_at") or r.get("created_at") or ""
    return PaymentGql(
        id=strawberry.ID(str(r["id"])),
        student_bill_id=strawberry.ID(str(r.get("student_bill_id") or r.get("studentBillId") or "")),
        student_id=strawberry.ID(str(r.get("student_id") or r.get("studentId") or "")),
        amount=int(r.get("amount") or 0),
        method=str(r.get("method") or ""),
        reference_no=r.get("reference_no") or None,
        status=str(r.get("status") or ""),
        paid_at=str(paid_at),
    )


def _gw_summary(r: dict[str, Any]) -> FinanceSummaryGql:
    return FinanceSummaryGql(
        total_billed=int(r.get("total_billed") or 0),
        total_paid=int(r.get("total_paid") or 0),
        total_outstanding=int(r.get("total_outstanding") or 0),
        unpaid_count=int(r.get("unpaid_count") or 0),
        partial_count=int(r.get("partial_count") or 0),
        paid_count=int(r.get("paid_count") or 0),
    )


def _gw_my_bill(r: dict[str, Any]) -> EducationBillGql:
    return EducationBillGql(
        id=strawberry.ID(str(r["id"])),
        title=str(r.get("title") or ""),
        student_id=strawberry.ID(str(r["student_id"])),
        student_name=str(r.get("student_name") or ""),
        due=int(r.get("due") or 0),
        due_date=r.get("due_date") or None,
    )


def _gw_bulk_preview(r: dict[str, Any]) -> BulkBillPreviewGql:
    return BulkBillPreviewGql(
        total_students=int(r.get("total_students") or 0),
        to_create=int(r.get("to_create") or 0),
        skipped_existing=int(r.get("skipped_existing") or 0),
        prorated_count=int(r.get("prorated_count") or 0),
        sample=[
            BulkBillSampleGql(
                student_nis=str(s.get("student_nis") or ""),
                student_name=str(s.get("student_name") or ""),
                amount=int(s.get("amount") or 0),
            )
            for s in (r.get("sample") or [])
        ],
    )


def _gw_bulk_result(r: dict[str, Any]) -> BulkBillResultGql:
    return BulkBillResultGql(
        created=int(r.get("created") or 0),
        skipped=int(r.get("skipped") or 0),
        total=int(r.get("total") or 0),
        duplicate=bool(r.get("duplicate")),
    )


def _gw_gateway_settings(r: dict[str, Any]) -> PaymentGatewaySettingsGql:
    return PaymentGatewaySettingsGql(
        provider=str(r.get("provider") or "midtrans"),
        environment=str(r.get("environment") or "sandbox"),
        merchant_id=r.get("merchant_id") or None,
        client_key=r.get("client_key") or None,
        has_server_key=bool(r.get("has_server_key")),
        server_key_masked=str(r.get("server_key_masked") or ""),
        is_active=bool(r.get("is_active")),
        verified_at=r.get("verified_at") or None,
        last_error=r.get("last_error") or None,
        webhook_path=str(r.get("webhook_path") or ""),
    )


def _gw_payment_link(r: dict[str, Any]) -> PaymentLinkGql:
    return PaymentLinkGql(
        order_id=str(r.get("order_id") or ""),
        snap_token=r.get("snap_token") or None,
        redirect_url=r.get("redirect_url") or None,
        gross_amount=int(r.get("gross_amount") or 0),
        status=str(r.get("status") or "pending"),
    )


async def _fetch_payment_gateway_settings(
    info: strawberry.Info,
) -> PaymentGatewaySettingsGql:
    """Shared implementation behind the ``paymentGatewaySettings`` query field.

    ``FinanceMutation.save_payment_gateway_settings`` returns the saved
    settings by calling this helper directly: the query resolver exists only
    on ``FinanceQuery``, so ``self.payment_gateway_settings`` on the mutation
    does not exist (and statically resolves to a ``StrawberryField``).
    """
    ctx = info.context
    access = await ctx.authenticate()
    if not _is_org_admin(access):
        raise GraphQLError("hanya owner/admin yang dapat mengelola integrasi pembayaran", extensions={"code": "PERMISSION_DENIED"})
    if domain_enabled("finance") and ctx._token():
        try:
            settings_gw = await FinanceServiceGateway().gateway_settings(
                token=ctx._token() or "", request_headers=_gw_headers(ctx),
            )
        except AppError as exc:
            raise _gw_error(exc) from exc
        return _gw_gateway_settings(settings_gw)
    async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
        r = await finance_repo.fetch_payment_gateway_settings_row(conn, str(access.organization_id))
    req = getattr(ctx, "request", None)
    tenant_host = (req.headers.get("x-tenant-host") if req else "") or (req.headers.get("host") if req else "") or ""
    host = tenant_host.split(":")[0]
    subdomain = host.split(".")[0] if "." in host else "tenant"
    if r is None:
        return PaymentGatewaySettingsGql(
            provider="midtrans", environment="sandbox", merchant_id=None, client_key=None,
            has_server_key=False, server_key_masked="", is_active=False, verified_at=None,
            last_error=None, webhook_path=f"/webhooks/midtrans/{subdomain}",
        )
    return PaymentGatewaySettingsGql(
        provider=r[0], environment=r[1], merchant_id=r[2], client_key=r[3],
        has_server_key=bool(r[4]), server_key_masked="••••••••" if r[4] else "",
        is_active=bool(r[5]), verified_at=r[6].isoformat() if r[6] else None,
        last_error=r[7], webhook_path=f"/webhooks/midtrans/{subdomain}",
    )


@strawberry.type
class FinanceQuery:
    @strawberry.field
    async def bill_types(self, info: strawberry.Info) -> list[BillTypeGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("finance") and ctx._token():
            try:
                rows_gw = await FinanceServiceGateway().bill_types(
                    token=ctx._token() or "", request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_bill_type(r) for r in rows_gw]
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await finance_repo.fetch_bill_types(conn)
        return [
            BillTypeGql(
                id=strawberry.ID(str(r[0])),
                school_id=strawberry.ID(str(r[1])),
                code=r[2],
                name=r[3],
                default_amount=int(r[4]),
                frequency=r[5],
                is_active=bool(r[6]),
            )
            for r in rows
        ]
    @strawberry.field
    async def student_bills(
        self, info: strawberry.Info, status: str | None = None
    ) -> list[StudentBillGql]:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("finance") and ctx._token():
            try:
                rows_gw = await FinanceServiceGateway().bills(
                    token=ctx._token() or "", status=status, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_student_bill(r) for r in rows_gw]
        where = "TRUE"
        params: dict[str, str] = {}
        if status:
            where = "status = :st"
            params["st"] = status
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await finance_repo.fetch_student_bills(conn, where, params)
        return [
            StudentBillGql(
                id=strawberry.ID(str(r[0])),
                school_id=strawberry.ID(str(r[1])),
                student_id=strawberry.ID(str(r[2])),
                bill_type_id=strawberry.ID(str(r[3])),
                title=r[4],
                amount=int(r[5]),
                discount_amount=int(r[6]),
                credit_applied=int(r[7]),
                paid_amount=int(r[8]),
                due_date=r[9].isoformat(),
                period_month=r[10],
                status=r[11],
                void_reason=r[12],
            )
            for r in rows
        ]
    @strawberry.field
    async def bill_payments(
        self, info: "strawberry.Info", student_bill_id: strawberry.ID | None = None,
        status: str | None = None, payment_id: strawberry.ID | None = None,
    ) -> list[PaymentGql]:
        """Payments for one bill (verification queue, US-42) or one payment (receipt)."""
        ctx: TenantContext = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.PAYMENT_READ)
        if domain_enabled("finance") and ctx._token():
            try:
                rows_gw = await FinanceServiceGateway().payments(
                    token=ctx._token() or "",
                    student_bill_id=str(student_bill_id) if student_bill_id else None,
                    status=status,
                    payment_id=str(payment_id) if payment_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_payment(r) for r in rows_gw]
        params: dict[str, Any] = {}
        clauses = []
        if student_bill_id:
            clauses.append("student_bill_id = :b")
            params["b"] = str(student_bill_id)
        if payment_id:
            clauses.append("id = :p")
            params["p"] = str(payment_id)
        if status:
            clauses.append("status = :st")
            params["st"] = status
        where = " AND ".join(clauses) if clauses else "TRUE"
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            rows = await finance_repo.fetch_bill_payments(conn, where, params)
        return [PaymentGql(
            id=strawberry.ID(str(r[0])), student_bill_id=strawberry.ID(str(r[1])),
            student_id=strawberry.ID(str(r[2])), amount=int(r[3]), method=r[4],
            reference_no=r[5], status=r[6], paid_at=r[7].isoformat() if r[7] else "",
        ) for r in rows]
    @strawberry.field
    async def finance_summary(self, info: strawberry.Info) -> FinanceSummaryGql:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("finance") and ctx._token():
            try:
                summary_gw = await FinanceServiceGateway().summary(
                    token=ctx._token() or "", request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_summary(summary_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await finance_repo.fetch_finance_summary(conn)
        billed = int(row[0]) if row else 0
        paid = int(row[1]) if row else 0
        return FinanceSummaryGql(
            total_billed=billed,
            total_paid=paid,
            total_outstanding=max(0, billed - paid),
            unpaid_count=int(row[2]) if row else 0,
            partial_count=int(row[3]) if row else 0,
            paid_count=int(row[4]) if row else 0,
        )
    @strawberry.field
    async def payment_gateway_settings(self, info: strawberry.Info) -> PaymentGatewaySettingsGql:
        return await _fetch_payment_gateway_settings(info)
    @strawberry.field
    async def my_bills(self, info: strawberry.Info, student_id: strawberry.ID | None = None) -> list[EducationBillGql]:
        """Tagihan belum lunas untuk siswa sendiri / anak orang tua (dengan id untuk bayar online)."""
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("finance") and ctx._token():
            try:
                rows_gw = await FinanceServiceGateway().my_bills(
                    token=ctx._token() or "",
                    student_id=str(student_id) if student_id else None,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_gw_my_bill(r) for r in rows_gw]
        me = str(access.user_id)
        roles = set(access.roles)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            ids: list[str] = []
            if student_id:
                sid = str(student_id)
                if "student" in roles:
                    ok = await finance_repo.fetch_student_bill_access_by_student_id(conn, sid, me)
                    if ok is None:
                        raise GraphQLError("tidak boleh melihat tagihan ini", extensions={"code": "PERMISSION_DENIED"})
                elif "parent" in roles:
                    ok = await finance_repo.fetch_student_bill_access_by_guardian(conn, sid, me)
                    if ok is None:
                        raise GraphQLError("tidak boleh melihat tagihan ini", extensions={"code": "PERMISSION_DENIED"})
                ids = [sid]
            elif "parent" in roles:
                rows = await finance_repo.fetch_guardian_student_ids(conn, me)
                ids = [str(r[0]) for r in rows]
            elif "student" in roles:
                sid = await finance_repo.fetch_student_id_by_user_id(conn, me)
                ids = [str(sid)] if sid else []
            elif access.has_org_role or roles & {"principal", "treasurer", "finance"}:
                rows = await finance_repo.fetch_student_ids_limited(conn)
                ids = [str(r[0]) for r in rows]
            if not ids:
                return []
            rows = await finance_repo.fetch_unpaid_bills_for_students(conn, ids)
        return [
            EducationBillGql(
                id=strawberry.ID(str(r[0])), title=r[1], student_id=strawberry.ID(str(r[2])), student_name=r[3],
                due=int(r[4] or 0), due_date=r[5].isoformat() if r[5] else None,
            )
            for r in rows
        ]


@strawberry.type
class FinanceMutation:
    @strawberry.mutation
    async def create_bill_type(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID,
        code: str,
        name: str,
        default_amount: int,
        frequency: str = "monthly",
    ) -> BillTypeGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.BILL_WRITE)
        if domain_enabled("finance") and ctx._token():
            try:
                created_gw = await FinanceServiceGateway().create_bill_type(
                    token=ctx._token() or "", school_id=str(school_id), code=code,
                    name=name, default_amount=default_amount, frequency=frequency,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_bill_type(created_gw)
        bt_id = uuid.uuid4()
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await finance_repo.insert_bill_type(
                conn, str(bt_id), str(school_id), code, name, default_amount, frequency,
            )
            await conn.commit()
        return BillTypeGql(
            id=strawberry.ID(str(bt_id)),
            school_id=school_id,
            code=code,
            name=name,
            default_amount=default_amount,
            frequency=frequency,
            is_active=True,
        )
    @strawberry.mutation
    async def preview_bulk_bills(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID,
        bill_type_id: strawberry.ID,
        title: str,
        due_date: str,
        period_month: str | None = None,
    ) -> BulkBillPreviewGql:
        """US-41: dry-run before commit — counts + 5 sample rows, no DB writes."""
        from app.domains.tenant.services.finance import compute_prorated_amount

        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.BILL_READ)
        if domain_enabled("finance") and ctx._token():
            try:
                preview_gw = await FinanceServiceGateway().preview_bulk_bills(
                    token=ctx._token() or "", school_id=str(school_id),
                    bill_type_id=str(bill_type_id), title=title, due_date=due_date,
                    period_month=period_month, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_bulk_preview(preview_gw)
        try:
            due = date.fromisoformat(due_date)
        except ValueError:
            raise GraphQLError("due_date must be YYYY-MM-DD", extensions={"code": "BAD_REQUEST"}) from None
        try:
            from app.services.config import ConfigContext as _CCtx
            from app.services.config import make_service as _mk
            from app.services.config_repo import SqlConfigRepo as _Repo

            _svc = _mk(_Repo(ctx.db))
            allow_prorate = bool(await _svc.resolve(
                _CCtx(organization_id=str(access.organization_id)), "billing.allow_prorate"))
        except Exception:
            allow_prorate = True
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            bt = await finance_repo.fetch_bill_type_amount_and_school(conn, str(bill_type_id))
            if bt is None or uuid.UUID(str(bt[1])) not in access.accessible_schools:
                raise GraphQLError("bill type not found/out of scope", extensions={"code": "NOT_FOUND"})
            base = int(bt[0])
            rows = await finance_repo.fetch_students_with_enrollment_for_preview(conn, str(school_id))
            existing = set()
            if period_month:
                ex = await finance_repo.fetch_existing_bill_student_ids(conn, str(school_id), str(bill_type_id), period_month)
                existing = {str(r[0]) for r in ex}
            eligible: list[BulkBillSampleGql] = []
            skipped = len(existing)
            prorated = 0
            for sid, nis, name, enrolled_at in rows:
                if str(sid) in existing:
                    continue
                amt = base
                if allow_prorate and enrolled_at is not None and period_month:
                    try:
                        em = enrolled_at
                        if hasattr(em, "date"):
                            em = em.date()
                        pm_y, pm_m = int(period_month[:4]), int(period_month[5:7])
                        if em.year == pm_y and em.month == pm_m and not (
                            em.year == due.year and em.month == due.month and em.day == 1
                        ):
                            amt = compute_prorated_amount(monthly_amount=base, enrollment_date=em)
                            if amt != base:
                                prorated += 1
                    except Exception:
                        amt = base
                if len(eligible) < 5:
                    eligible.append(BulkBillSampleGql(student_nis=str(nis), student_name=str(name), amount=amt))
            total_new = len(rows) - skipped
        return BulkBillPreviewGql(
            total_students=len(rows), to_create=total_new, skipped_existing=skipped,
            prorated_count=prorated, sample=eligible,
        )
    @strawberry.mutation
    async def generate_bulk_bills(
        self,
        info: strawberry.Info,
        school_id: strawberry.ID,
        bill_type_id: strawberry.ID,
        title: str,
        due_date: str,
        period_month: str | None = None,
        idempotency_key: str | None = None,
    ) -> BulkBillResultGql:
        """US-41: idempotent bulk generate. Same key → previous result (0 dupes on
        double-run). Prorates mid-month enrollments (07 §7.5.2); backdated periods
        need billing.allow_backdated_bills (D8, default true)."""
        from datetime import date as _date

        from app.domains.tenant.services.finance import compute_prorated_amount

        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.BILL_WRITE)
        if domain_enabled("finance") and ctx._token():
            try:
                result_gw = await FinanceServiceGateway().generate_bulk_bills(
                    token=ctx._token() or "", school_id=str(school_id),
                    bill_type_id=str(bill_type_id), title=title, due_date=due_date,
                    period_month=period_month, idempotency_key=idempotency_key,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_bulk_result(result_gw)
        if uuid.UUID(str(school_id)) not in access.accessible_schools:
            raise GraphQLError("school out of scope", extensions={"code": "PERMISSION_DENIED"})
        try:
            due = date.fromisoformat(due_date)
        except ValueError:
            raise GraphQLError("due_date must be YYYY-MM-DD", extensions={"code": "BAD_REQUEST"}) from None
        try:
            from app.services.config import ConfigContext as _CCtx
            from app.services.config import make_service as _mk
            from app.services.config_repo import SqlConfigRepo as _Repo

            _svc = _mk(_Repo(ctx.db))
            _cctx = _CCtx(organization_id=str(access.organization_id))
            allow_prorate = bool(await _svc.resolve(_cctx, "billing.allow_prorate"))
            allow_backdated = bool(await _svc.resolve(_cctx, "billing.allow_backdated_bills"))
        except Exception:
            allow_prorate, allow_backdated = True, True
        if period_month:
            try:
                pm_y, pm_m = int(period_month[:4]), int(period_month[5:7])
                if (pm_y, pm_m) < (due.year, due.month) or _date(pm_y, pm_m, 1) < _date.today().replace(day=1):
                    if not allow_backdated:
                        raise GraphQLError(
                            "backdated billing disabled by config", extensions={"code": "PRECONDITION_FAILED"})
            except GraphQLError:
                raise
            except Exception:
                raise GraphQLError("period_month must be YYYY-MM", extensions={"code": "BAD_REQUEST"}) from None
        key = (idempotency_key or "").strip() or f"{school_id}:{bill_type_id}:{period_month}:{due_date}:{title.strip().lower()}"
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            prev = await finance_repo.fetch_bulk_bill_run_by_key(conn, key)
            if prev is not None:
                return BulkBillResultGql(created=int(prev[0]), skipped=int(prev[1]), total=int(prev[2]), duplicate=True)
            bt = await finance_repo.fetch_bill_type_amount_and_school(conn, str(bill_type_id))
            if bt is None or uuid.UUID(str(bt[1])) not in access.accessible_schools:
                raise GraphQLError("bill type not found/out of scope", extensions={"code": "NOT_FOUND"})
            base = int(bt[0])
            rows = await finance_repo.fetch_students_with_enrollment_for_bulk(conn, str(school_id))
            created = skipped = 0
            for sid, _nis, enrolled_at in rows:
                amt = base
                if allow_prorate and enrolled_at is not None and period_month:
                    try:
                        em = enrolled_at() if callable(enrolled_at) else enrolled_at
                        if hasattr(em, "date") and not isinstance(em, _date):
                            em = em.date()
                        pm_y, pm_m = int(period_month[:4]), int(period_month[5:7])
                        if isinstance(em, _date) and em.year == pm_y and em.month == pm_m:
                            amt = compute_prorated_amount(monthly_amount=base, enrollment_date=em)
                    except Exception:
                        amt = base
                try:
                    await finance_repo.insert_generated_student_bill(
                        conn, str(uuid.uuid4()), str(school_id), str(sid),
                        str(bill_type_id), title.strip(), amt, due, period_month,
                    )
                    created += 1
                except Exception:
                    # unique violation (period dedupe) or other conflict → skip, keep going
                    skipped += 1
            await finance_repo.insert_bulk_bill_run(
                conn, str(uuid.uuid4()), key, str(school_id), str(bill_type_id),
                title.strip(), due, period_month, len(rows), created, skipped, str(access.user_id),
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="bill.bulk_generate", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(school_id)),
                     entity_type="bill_types", entity_id=uuid.UUID(str(bill_type_id)),
                     after={"created": created, "skipped": skipped, "key": key})
        return BulkBillResultGql(created=created, skipped=skipped, total=len(rows), duplicate=False)
    @strawberry.mutation
    async def record_payment(
        self,
        info: strawberry.Info,
        student_bill_id: strawberry.ID,
        amount: int,
        method: str = "transfer",
        reference_no: str | None = None,
        notes: str | None = None,
    ) -> PaymentGql:
        """US-42: cashier records → status pending (reduces nothing yet).
        Verification happens in verify_payment (approve → bill updated)."""
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.BILL_WRITE)
        if domain_enabled("finance") and ctx._token():
            try:
                payment_gw = await FinanceServiceGateway().record_payment(
                    token=ctx._token() or "", student_bill_id=str(student_bill_id),
                    amount=amount, method=method, reference_no=reference_no, notes=notes,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_payment(payment_gw)
        if amount <= 0:
            raise GraphQLError("amount must be greater than 0", extensions={"code": "BAD_REQUEST"})
        pay_id = uuid.uuid4()
        now = datetime.now(timezone.utc)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            bill = await finance_repo.fetch_bill_school_student_status(conn, str(student_bill_id))
            if bill is None or uuid.UUID(str(bill[0])) not in access.accessible_schools:
                raise GraphQLError("bill not found/out of scope", extensions={"code": "NOT_FOUND"})
            if bill[2] == "void":
                raise GraphQLError("bill is void", extensions={"code": "PRECONDITION_FAILED"})
            await finance_repo.insert_payment(
                conn, str(pay_id), str(bill[0]), str(student_bill_id),
                str(bill[1]), amount, method, reference_no, now, notes,
            )
            await conn.commit()
        return PaymentGql(
            id=strawberry.ID(str(pay_id)),
            student_bill_id=student_bill_id,
            student_id=strawberry.ID(str(bill[1])),
            amount=amount,
            method=method,
            reference_no=reference_no,
            status="pending",
            paid_at=now.isoformat(),
        )
    @strawberry.mutation
    async def verify_payment(
        self, info: strawberry.Info, payment_id: strawberry.ID,
        approve: bool, reason: str | None = None,
    ) -> PaymentGql:
        """US-42/44: verify → bill updated (paid/partial); reject needs a reason.
        Overpayment auto-applies to the student's oldest unpaid bills (credit);
        leftover is reported as unallocated credit."""

        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.BILL_WRITE)
        if domain_enabled("finance") and ctx._token():
            try:
                verified_gw = await FinanceServiceGateway().verify_payment(
                    token=ctx._token() or "", payment_id=str(payment_id),
                    approve=approve, reason=reason, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_payment(verified_gw)
        now = datetime.now(timezone.utc)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            p = await finance_repo.fetch_payment_by_id(conn, str(payment_id))
            if p is None:
                raise GraphQLError("payment not found", extensions={"code": "NOT_FOUND"})
            _pid, school_id, bill_id, student_id, amount, method, ref_no, status, paid_at = (
                str(p[0]), str(p[1]), str(p[2]), str(p[3]), int(p[4]), p[5], p[6], p[7], p[8])
            if uuid.UUID(school_id) not in access.accessible_schools:
                raise GraphQLError("out of scope", extensions={"code": "PERMISSION_DENIED"})
            if status != "pending":
                raise GraphQLError(
                    f"payment already {status}", extensions={"code": "CONFLICT"})
            if approve:
                bill = await finance_repo.fetch_bill_amounts_by_id(conn, bill_id)
                if bill is None or bill[4] == "void":
                    raise GraphQLError("bill not found or void", extensions={"code": "PRECONDITION_FAILED"})
                try:
                    alloc = allocate_payment(
                        amount=int(bill[0]), discount_amount=int(bill[1]),
                        credit_applied=int(bill[2]), current_paid=int(bill[3]),
                        payment_amount=amount,
                    )
                except ValueError as ve:
                    raise GraphQLError(str(ve), extensions={"code": "BAD_REQUEST"}) from ve
                await finance_repo.update_student_bill_paid_amount(conn, alloc.new_paid_amount, alloc.new_status, bill_id)
                leftover = alloc.excess_credit
                if leftover > 0:
                    # auto-apply to oldest unpaid bills (US-44); remainder stays as unallocated credit
                    others = await finance_repo.fetch_other_unpaid_bills_for_student(conn, student_id, bill_id)
                    for o in others:
                        if leftover <= 0:
                            break
                        try:
                            a2 = allocate_payment(
                                amount=int(o[1]), discount_amount=int(o[2]),
                                credit_applied=int(o[3]), current_paid=int(o[4]),
                                payment_amount=leftover,
                            )
                        except ValueError:
                            break
                        await finance_repo.update_student_bill_paid_amount(conn, a2.new_paid_amount, a2.new_status, str(o[0]))
                        leftover -= (a2.new_paid_amount - int(o[4]))
                await finance_repo.update_payment_verified(
                    conn, str(access.user_id), now, bill_id and str(payment_id),
                    f" [unallocated credit: {leftover}]" if leftover > 0 else "",
                )
                new_status = "verified"
            else:
                reason_text = (reason or "").strip()
                if not reason_text:
                    raise GraphQLError("rejection reason required", extensions={"code": "BAD_REQUEST"})
                await finance_repo.update_payment_rejected(conn, str(access.user_id), now, reason_text, str(payment_id))
                new_status = "rejected"
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action=f"payment.{new_status}", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(school_id),
                     entity_type="payments", entity_id=uuid.UUID(str(payment_id)),
                     after={"status": new_status, "bill": bill_id if approve else None})
        return PaymentGql(
            id=strawberry.ID(str(payment_id)), student_bill_id=strawberry.ID(bill_id),
            student_id=strawberry.ID(student_id), amount=amount, method=method,
            reference_no=ref_no, status=new_status,
            paid_at=paid_at.isoformat() if paid_at else now.isoformat(),
        )
    @strawberry.mutation
    async def void_bill(
        self, info: strawberry.Info, student_bill_id: strawberry.ID, reason: str
    ) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.BILL_VOID)
        if domain_enabled("finance") and ctx._token():
            try:
                return await FinanceServiceGateway().void_bill(
                    token=ctx._token() or "", student_bill_id=str(student_bill_id),
                    reason=reason, request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        if not (reason or "").strip():
            raise GraphQLError("void reason required", extensions={"code": "BAD_REQUEST"})
        status = compute_bill_status(amount=0, discount_amount=0, credit_applied=0, paid_amount=0, is_void=True)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            b = await finance_repo.fetch_bill_school_and_paid(conn, str(student_bill_id))
            if b is None or uuid.UUID(str(b[0])) not in access.accessible_schools:
                raise GraphQLError("bill not found/out of scope", extensions={"code": "NOT_FOUND"})
            if int(b[1] or 0) > 0:
                raise GraphQLError(
                    "bill already has payments — refund instead of void", extensions={"code": "PRECONDITION_FAILED"})
            await finance_repo.void_student_bill(conn, status, reason.strip(), str(student_bill_id))
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        _audit.audit(action="bill.void", actor_user_id=access.user_id,
                     organization_id=access.organization_id, school_id=uuid.UUID(str(b[0])),
                     entity_type="student_bills", entity_id=uuid.UUID(str(student_bill_id)),
                     after={"reason": reason.strip()})
        return True
    @strawberry.mutation
    async def save_payment_gateway_settings(
        self, info: strawberry.Info, environment: str, client_key: str,
        server_key: str | None = None, merchant_id: str | None = None, is_active: bool = True,
    ) -> PaymentGatewaySettingsGql:
        from app.services import payments as _payments
        from app.services.secrets import decrypt_secret, encrypt_secret

        ctx = info.context
        access = await ctx.authenticate()
        if not _is_org_admin(access):
            raise GraphQLError("hanya owner/admin yang dapat mengelola integrasi pembayaran", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("finance") and ctx._token():
            try:
                saved_gw = await FinanceServiceGateway().save_gateway_settings(
                    token=ctx._token() or "", environment=environment,
                    client_key=client_key, server_key=server_key,
                    merchant_id=merchant_id, is_active=is_active,
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_gateway_settings(saved_gw)
        env = (environment or "sandbox").strip().lower()
        if env not in {"sandbox", "production"}:
            raise GraphQLError("environment harus sandbox|production", extensions={"code": "BAD_REQUEST"})
        if not (client_key or "").strip():
            raise GraphQLError("Client key wajib diisi", extensions={"code": "BAD_REQUEST"})
        org = str(access.organization_id)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            existing = await finance_repo.fetch_gateway_server_key_and_environment(conn, org)
        if server_key and server_key.strip():
            plain_key = server_key.strip()
            cipher = encrypt_secret(plain_key, org, "midtrans", env)
        elif existing is not None and existing[1] == env:
            plain_key = decrypt_secret(existing[0], org, "midtrans", env)
            cipher = existing[0]
        else:
            raise GraphQLError("Server key wajib diisi", extensions={"code": "BAD_REQUEST"})
        ok, err = await _payments.validate_server_key(plain_key, env == "production")
        if not ok:
            raise GraphQLError(err or "Server key tidak valid", extensions={"code": "BAD_REQUEST"})
        now = datetime.now(timezone.utc)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await finance_repo.upsert_payment_gateway_credentials(
                conn, str(uuid.uuid4()), org, env, (merchant_id or "").strip() or None,
                client_key.strip(), cipher, is_active, now, str(access.user_id),
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit
        _audit.audit(action="payment_gateway.update", actor_user_id=access.user_id, organization_id=access.organization_id,
                     entity_type="payment_gateway_credentials", after={"provider": "midtrans", "environment": env, "active": is_active})
        # payment_gateway_settings is a FinanceQuery field resolver, not a
        # FinanceMutation method; call the shared helper backing that field
        # to return the saved settings.
        return await _fetch_payment_gateway_settings(info)
    @strawberry.mutation
    async def test_payment_gateway_connection(self, info: strawberry.Info) -> PaymentTestResultGql:
        from app.services import payments as _payments
        from app.services.secrets import decrypt_secret

        ctx = info.context
        access = await ctx.authenticate()
        if not _is_org_admin(access):
            raise GraphQLError("hanya owner/admin", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("finance") and ctx._token():
            try:
                result_gw = await FinanceServiceGateway().test_gateway_connection(
                    token=ctx._token() or "", request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return PaymentTestResultGql(
                ok=bool(result_gw.get("ok")), message=result_gw.get("message") or None,
            )
        org = str(access.organization_id)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            row = await finance_repo.fetch_gateway_environment_and_server_key(conn, org)
        if row is None:
            return PaymentTestResultGql(ok=False, message="Kredensial Midtrans belum disimpan")
        key = decrypt_secret(row[1], org, "midtrans", row[0])
        ok, err = await _payments.validate_server_key(key, row[0] == "production")
        return PaymentTestResultGql(ok=ok, message=err)
    @strawberry.mutation
    async def create_bill_payment_link(self, info: strawberry.Info, student_bill_id: strawberry.ID) -> PaymentLinkGql:
        from app.core.config import settings as _settings
        from app.services import payments as _payments
        from app.services.secrets import decrypt_secret

        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("finance") and ctx._token():
            try:
                link_gw = await FinanceServiceGateway().create_payment_link(
                    token=ctx._token() or "", student_bill_id=str(student_bill_id),
                    request_headers=_gw_headers(ctx),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _gw_payment_link(link_gw)
        me = str(access.user_id)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            bill = await finance_repo.fetch_bill_for_payment_link(conn, str(student_bill_id))
            if bill is None:
                raise GraphQLError("tagihan tidak ditemukan", extensions={"code": "NOT_FOUND"})
            if int(bill[4] or 0) <= 0:
                raise GraphQLError("tagihan sudah lunas", extensions={"code": "PRECONDITION_FAILED"})
            allowed = _is_org_admin(access) or bool(set(access.roles) & {"principal", "treasurer", "finance"})
            if not allowed:
                own = await finance_repo.fetch_bill_payer_access(conn, str(bill[2]), me)
                allowed = own is not None
            if not allowed:
                raise GraphQLError("tidak boleh membayar tagihan ini", extensions={"code": "PERMISSION_DENIED"})
            cred = await finance_repo.fetch_gateway_credentials_for_link(conn, str(access.organization_id))
            if cred is None or not cred[2]:
                raise GraphQLError("Payment gateway tenant belum aktif", extensions={"code": "PRECONDITION_FAILED"})
            env = cred[0]
            server_key = decrypt_secret(cred[1], str(access.organization_id), "midtrans", env)
            order_id = f"EDU-{str(bill[0])[:8]}-{uuid.uuid4().hex[:8]}"
            try:
                resp = await _payments.create_snap_transaction(
                    server_key=server_key, is_production=(env == "production"), order_id=order_id,
                    gross_amount=int(bill[4]), customer_name=bill[5] or "Siswa", item_title=bill[3] or "Tagihan",
                    finish_url=f"{_settings().frontend_url}/finance/bills",
                )
            except Exception as exc:  # noqa: BLE001
                raise GraphQLError(f"Gagal membuat transaksi Midtrans: {exc}", extensions={"code": "BAD_REQUEST"}) from exc
            tid = uuid.uuid4()
            await finance_repo.insert_payment_gateway_transaction(
                conn, str(tid), str(bill[1]), str(access.organization_id), str(bill[0]),
                env, order_id, int(bill[4]), resp.get("token"), resp.get("redirect_url"),
            )
            await conn.commit()
        return PaymentLinkGql(
            order_id=order_id, snap_token=resp.get("token"), redirect_url=resp.get("redirect_url"),
            gross_amount=int(bill[4]), status="pending",
        )
