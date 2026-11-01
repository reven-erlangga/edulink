"""Subscriptions & invoices (platform) — plans/22 §22.3 billing gate + `10` §10.5.

Revision ID: 0006_subscriptions_billing
Revises: 0005_tenants_db_nonunique
Create Date: 2026-11-01

Status machine subscription:
  trial → active (payment received)
  trial → past_due (trial cut + unpaid / rollover without payment)
  past_due → suspended (after grace 5d, `suspend:overdue`)
  active → suspended (manual/admin)
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB  # noqa: F401

revision = "0006_subscriptions_billing"
down_revision = "0005_tenants_db_nonunique"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "subscriptions",
        sa.Column("id", sa.Uuid, primary_key=True),
        sa.Column("tenant_id", sa.Uuid, sa.ForeignKey("tenants.id"), nullable=False),
        sa.Column("plan_code", sa.String(30), nullable=False),
        sa.Column(
            "status", sa.String(20), nullable=False, server_default="trial",
            comment="trial|active|past_due|suspended|canceled",
        ),
        sa.Column("billing_cycle", sa.String(10), nullable=False, server_default="monthly"),
        sa.Column("trial_ends_at", sa.DateTime(timezone=True)),
        sa.Column("current_period_start", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("current_period_end", sa.DateTime(timezone=True), nullable=False),
        sa.Column("canceled_at", sa.DateTime(timezone=True)),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.CheckConstraint(
            "status IN ('trial','active','past_due','suspended','canceled')",
            name="ck_sub_status_valid",
        ),
    )
    op.create_index("ix_sub_tenant", "subscriptions", ["tenant_id"])
    op.create_index("ix_sub_status", "subscriptions", ["status"])

    op.create_table(
        "invoices",
        sa.Column("id", sa.Uuid, primary_key=True),
        sa.Column("tenant_id", sa.Uuid, sa.ForeignKey("tenants.id"), nullable=False),
        sa.Column("subscription_id", sa.Uuid, sa.ForeignKey("subscriptions.id")),
        sa.Column("amount", sa.Integer, nullable=False),
        sa.Column("status", sa.String(16), nullable=False, server_default="open"),
        sa.Column("period_start", sa.DateTime(timezone=True)),
        sa.Column("period_end", sa.DateTime(timezone=True)),
        sa.Column("due_at", sa.DateTime(timezone=True)),
        sa.Column("paid_at", sa.DateTime(timezone=True)),
        sa.Column("paid_via", sa.String(60)),
        sa.Column("void_reason", sa.Text),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.CheckConstraint("status IN ('open','paid','void')", name="ck_invoice_status_valid"),
    )
    op.create_index("ix_invoice_tenant", "invoices", ["tenant_id"])


def downgrade() -> None:
    op.drop_table("invoices")
    op.drop_table("subscriptions")
