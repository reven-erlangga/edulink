"""Payment gateway per tenant (Midtrans) + transaksi.

Revision ID: 0021_payment_gateway
Revises: 0020_push_tasks
Create Date: 2026-12-20
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0021_payment_gateway"
down_revision = "0020_push_tasks"
branch_labels = None
depends_on = None


def _enable_org_rls(table: str) -> None:
    op.execute(f"ALTER TABLE {table} ENABLE ROW LEVEL SECURITY")
    op.execute(f"ALTER TABLE {table} FORCE ROW LEVEL SECURITY")
    op.execute(f"""
CREATE POLICY {table}_org_isolation ON {table}
  FOR ALL TO edulink_api
  USING (organization_id = app_setting_uuid('app.current_organization'))
""")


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
        "payment_gateway_credentials",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("provider", sa.String(30), nullable=False, server_default="midtrans"),
        sa.Column("environment", sa.String(20), nullable=False, server_default="sandbox"),
        sa.Column("merchant_id", sa.String(120), nullable=True),
        sa.Column("client_key", sa.String(255), nullable=True),
        sa.Column("server_key_ciphertext", sa.Text(), nullable=False),
        sa.Column("key_version", sa.String(40), nullable=False, server_default="v1"),
        sa.Column("is_active", sa.Boolean(), nullable=False, server_default="false"),
        sa.Column("verified_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("last_error", sa.Text(), nullable=True),
        sa.Column("created_by", sa.Uuid(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("updated_by", sa.Uuid(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.UniqueConstraint("organization_id", "provider", name="uq_payment_gateway_org_provider"),
        sa.CheckConstraint("environment IN ('sandbox','production')", name="ck_payment_env_valid"),
    )
    _enable_org_rls("payment_gateway_credentials")

    op.create_table(
        "payment_gateway_transactions",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("student_bill_id", sa.Uuid(), sa.ForeignKey("student_bills.id"), nullable=False),
        sa.Column("payment_id", sa.Uuid(), sa.ForeignKey("payments.id"), nullable=True),
        sa.Column("provider", sa.String(30), nullable=False, server_default="midtrans"),
        sa.Column("environment", sa.String(20), nullable=False, server_default="sandbox"),
        sa.Column("order_id", sa.String(140), nullable=False, unique=True),
        sa.Column("gross_amount", sa.Integer(), nullable=False),
        sa.Column("snap_token", sa.Text(), nullable=True),
        sa.Column("redirect_url", sa.Text(), nullable=True),
        sa.Column("status", sa.String(20), nullable=False, server_default="pending"),
        sa.Column("provider_status", sa.String(40), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_pg_tx_bill", "payment_gateway_transactions", ["student_bill_id"])
    op.create_index("ix_pg_tx_school", "payment_gateway_transactions", ["school_id"])
    _enable_school_rls("payment_gateway_transactions")


def downgrade() -> None:
    op.drop_table("payment_gateway_transactions")
    op.drop_table("payment_gateway_credentials")
