"""Finance hardening: bulk-bill idempotency ledger + dedupe index (US-41).

Revision ID: 0017_finance_runs
Revises: 0016_academic_core
Create Date: 2026-12-10
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0017_finance_runs"
down_revision = "0016_academic_core"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "bulk_bill_runs",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("idempotency_key", sa.String(64), nullable=False, unique=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("bill_type_id", sa.Uuid(), sa.ForeignKey("bill_types.id"), nullable=False),
        sa.Column("title", sa.String(200), nullable=False),
        sa.Column("due_date", sa.Date(), nullable=False),
        sa.Column("period_month", sa.String(7), nullable=True),
        sa.Column("total", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("created_count", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("skipped_count", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("status", sa.String(20), nullable=False, server_default="completed"),
        sa.Column("created_by", sa.Uuid(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.execute("ALTER TABLE bulk_bill_runs ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE bulk_bill_runs FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY bulk_bill_runs_school_isolation ON bulk_bill_runs
  FOR ALL TO edulink_api
  USING (school_id IN (SELECT id FROM schools WHERE organization_id = current_setting('app.current_organization', true)::uuid))
""")
    # Dedupe guard: same type + student + period generated twice → 0 duplicates.
    # Partial index: only dated (period) runs dedupe; ad-hoc bills stay flexible.
    op.execute("""
CREATE UNIQUE INDEX uq_student_bill_period
  ON student_bills (school_id, bill_type_id, student_id, period_month)
  WHERE period_month IS NOT NULL
""")


def downgrade() -> None:
    op.execute("DROP INDEX IF EXISTS uq_student_bill_period")
    op.drop_table("bulk_bill_runs")
