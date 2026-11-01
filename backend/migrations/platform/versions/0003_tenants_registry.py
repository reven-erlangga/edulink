"""tenants catalog + provisioning jobs journal — plans/22 (PC-0)

Revision ID: 0003_tenants_registry
Revises: 0002_plans
Create Date: 2026-10-31
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "0003_tenants_registry"
down_revision = "0002_plans"
branch_labels = None
depends_on = None

CHECK_STATUS = """
  CHECK (status IN ('provisioning','active','suspended','terminating','terminated','failed'))
"""
CHECK_STEP = """
  CHECK (status IN ('pending','running','done','failed'))
"""


def upgrade() -> None:
    op.create_table(
        "tenants",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("subdomain", sa.String(63), nullable=False, unique=True),
        sa.Column("name", sa.String(255), nullable=False),
        sa.Column("db_name", sa.String(63), nullable=False, unique=True),
        sa.Column("db_endpoint", sa.String(255)),  # NULL = cluster utama
        sa.Column("plan_code", sa.String(30), nullable=False),
        sa.Column(
            "status", sa.String(20), nullable=False, server_default="provisioning",
            comment="provisioning|active|suspended|terminating|terminated|failed",
        ),
        sa.Column("owner_email", sa.String(255)),
        sa.Column("provisioned_by", sa.Uuid),
        sa.Column("provisioning_started_at", sa.DateTime(timezone=True)),
        sa.Column("provisioned_at", sa.DateTime(timezone=True)),
        sa.Column("archived_at", sa.DateTime(timezone=True)),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.CheckConstraint("status IN ('provisioning','active','suspended','terminating','terminated','failed')",
                           name="ck_tenants_status_valid"),
    )
    op.create_index("ix_tenants_status", "tenants", ["status"])

    op.create_table(
        "tenant_provisioning_jobs",
        sa.Column("id", sa.BigInteger, primary_key=True, autoincrement=True),
        sa.Column("tenant_id", sa.Uuid, sa.ForeignKey("tenants.id"), nullable=False),
        sa.Column("step_key", sa.String(40), nullable=False),
        sa.Column("status", sa.String(10), nullable=False, server_default="pending"),
        sa.Column("attempt", sa.Integer, nullable=False, server_default="0"),
        sa.Column("error", sa.Text),
        sa.Column("context", JSONB, server_default="{}"),
        sa.Column("started_at", sa.DateTime(timezone=True)),
        sa.Column("finished_at", sa.DateTime(timezone=True)),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.UniqueConstraint("tenant_id", "step_key", name="uq_tenant_step"),
        sa.CheckConstraint("status IN ('pending','running','done','failed')", name="ck_job_status_valid"),
    )
    op.create_index("ix_tenant_jobs_tenant", "tenant_provisioning_jobs", ["tenant_id"])


def downgrade() -> None:
    op.drop_table("tenant_provisioning_jobs")
    op.drop_table("tenants")
