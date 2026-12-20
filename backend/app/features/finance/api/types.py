from __future__ import annotations

import strawberry


@strawberry.type
class BillTypeGql:
    id: strawberry.ID
    school_id: strawberry.ID
    code: str
    name: str
    default_amount: int
    frequency: str
    is_active: bool


@strawberry.type
class StudentBillGql:
    id: strawberry.ID
    school_id: strawberry.ID
    student_id: strawberry.ID
    bill_type_id: strawberry.ID
    title: str
    amount: int
    discount_amount: int
    credit_applied: int
    paid_amount: int
    due_date: str
    period_month: str | None
    status: str
    void_reason: str | None


@strawberry.type
class PaymentGql:
    id: strawberry.ID
    student_bill_id: strawberry.ID
    student_id: strawberry.ID
    amount: int
    method: str
    reference_no: str | None
    status: str
    paid_at: str


@strawberry.type
class FinanceSummaryGql:
    total_billed: int
    total_paid: int
    total_outstanding: int
    unpaid_count: int
    partial_count: int
    paid_count: int


@strawberry.type
class BulkBillSampleGql:
    student_nis: str
    student_name: str
    amount: int


@strawberry.type
class BulkBillPreviewGql:
    total_students: int
    to_create: int
    skipped_existing: int
    prorated_count: int
    sample: list[BulkBillSampleGql]


@strawberry.type
class BulkBillResultGql:
    created: int
    skipped: int
    total: int
    duplicate: bool


@strawberry.type
class PaymentGatewaySettingsGql:
    provider: str
    environment: str
    merchant_id: str | None
    client_key: str | None
    has_server_key: bool
    server_key_masked: str
    is_active: bool
    verified_at: str | None
    last_error: str | None
    webhook_path: str


@strawberry.type
class PaymentLinkGql:
    order_id: str
    snap_token: str | None
    redirect_url: str | None
    gross_amount: int
    status: str


@strawberry.type
class PaymentTestResultGql:
    ok: bool
    message: str | None


@strawberry.type
class EducationBillGql:
    id: strawberry.ID
    title: str
    student_id: strawberry.ID
    student_name: str
    due: int
    due_date: str | None
