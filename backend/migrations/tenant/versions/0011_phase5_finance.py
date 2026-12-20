"""Phase 5 finance tables: bill_types, student_bills, payments.

Revision ID: 0011_phase5_finance
Revises: 0010_phase3_academics_compliance
Create Date: 2026-12-01
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0011_phase5_finance"
down_revision = "0010_phase3_academics_compliance"
branch_labels = None
depends_on = None


def _enable_school_rls(table: str) -> None:
    op.execute(f"ALTER TABLE {table} ENABLE ROW LEVEL SECURITY")
    op.execute(f"ALTER TABLE {table} FORCE ROW LEVEL SECURITY")
    op.execute(f"""
CREATE POLICY {table}_org_isolation ON {table}
  FOR ALL TO edulink_api
  USING (school_id IN (SELECT id FROM schools WHERE organization_id = app_setting_uuid('app.current_organization')))
""")


def upgrade() -> None:
    op.create_table(
        "bill_types",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("code", sa.String(40), nullable=False),
        sa.Column("name", sa.String(150), nullable=False),
        sa.Column("default_amount", sa.Integer(), nullable=False),
        sa.Column("frequency", sa.String(20), nullable=False, server_default="monthly"),
        sa.Column("is_active", sa.Boolean(), nullable=False, server_default=sa.text("true")),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_bill_types_school_code", "bill_types", ["school_id", "code"], unique=True)
    _enable_school_rls("bill_types")

    op.create_table(
        "student_bills",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("student_id", sa.Uuid(), sa.ForeignKey("students.id"), nullable=False),
        sa.Column("bill_type_id", sa.Uuid(), sa.ForeignKey("bill_types.id"), nullable=False),
        sa.Column("academic_year_id", sa.Uuid(), sa.ForeignKey("academic_years.id"), nullable=True),
        sa.Column("title", sa.String(200), nullable=False),
        sa.Column("amount", sa.Integer(), nullable=False),
        sa.Column("discount_amount", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("credit_applied", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("paid_amount", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("due_date", sa.Date(), nullable=False),
        sa.Column("period_month", sa.String(7), nullable=True),
        sa.Column("status", sa.String(20), nullable=False, server_default="unpaid"),
        sa.Column("void_reason", sa.String(255), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_student_bills_school_status", "student_bills", ["school_id", "status"])
    op.create_index("ix_student_bills_student", "student_bills", ["student_id"])
    _enable_school_rls("student_bills")

    op.create_table(
        "payments",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("student_bill_id", sa.Uuid(), sa.ForeignKey("student_bills.id"), nullable=False),
        sa.Column("student_id", sa.Uuid(), sa.ForeignKey("students.id"), nullable=False),
        sa.Column("amount", sa.Integer(), nullable=False),
        sa.Column("method", sa.String(30), nullable=False, server_default="transfer"),
        sa.Column("reference_no", sa.String(100), nullable=True),
        sa.Column("receipt_url", sa.String(400), nullable=True),
        sa.Column("status", sa.String(20), nullable=False, server_default="verified"),
        sa.Column("verified_by", sa.Uuid(), nullable=True),
        sa.Column("verified_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("paid_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("notes", sa.Text(), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_payments_bill", "payments", ["student_bill_id"])
    _enable_school_rls("payments")


def downgrade() -> None:
    op.drop_table("payments")
    op.drop_table("student_bills")
    op.drop_table("bill_types")
