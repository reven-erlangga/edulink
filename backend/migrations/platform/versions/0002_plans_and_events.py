"""plans (billing tier) — database `edulink_platform`

Revision ID: 0002_plans
Revises: 0001_platform_core
Create Date: 2026-10-30

Harga & limit = baris database, diedit via Plan Builder (plans/17 §17.4) —
seed baris via scripts/seed_config.py (bukan di migration, supaya harga bisa
diubah superadmin tanpa migration).
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "0002_plans"
down_revision = "0001_platform_core"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "plans",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("code", sa.String(30), nullable=False, unique=True),
        sa.Column("name", sa.String(120), nullable=False),
        sa.Column("description", sa.Text),
        sa.Column("price_monthly", sa.Integer),  # null = custom
        sa.Column("price_yearly", sa.Integer),
        sa.Column("trial_days", sa.Integer, nullable=False, server_default="14"),
        sa.Column("trial_max_students", sa.Integer, nullable=False, server_default="100"),
        sa.Column("max_schools", sa.Integer),  # null = unlimited (enterprise) — deviasi kecil dari 04 (ditandai di 04)
        sa.Column("max_students", sa.Integer),  # null = unlimited
        sa.Column("max_storage_gb", sa.Integer),
        sa.Column("max_admin_users", sa.Integer),
        sa.Column("max_teacher_users", sa.Integer),
        sa.Column("retention_days_after_terminate", sa.Integer, nullable=False, server_default="90"),
        sa.Column("is_active", sa.Boolean, nullable=False, server_default="true"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
    )

    op.create_table(
        "product_events",
        sa.Column("id", sa.BigInteger, primary_key=True, autoincrement=True),
        sa.Column("event", sa.String(100), nullable=False),
        sa.Column("organization_id", sa.Uuid),
        sa.Column("user_id", sa.Uuid),
        sa.Column("actor_role", sa.String(30)),
        sa.Column("properties", JSONB, server_default="{}"),
        sa.Column("occurred_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_product_events_event", "product_events", ["event", "occurred_at"])
    op.create_index("ix_product_events_org", "product_events", ["organization_id", "occurred_at"])


def downgrade() -> None:
    op.drop_table("product_events")
    op.drop_table("plans")
