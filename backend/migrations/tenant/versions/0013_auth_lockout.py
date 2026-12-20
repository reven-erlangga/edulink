"""Auth hardening: lockout + password resets (tenant) — plans/10 §10.8, plans/02 B4.

Revision ID: 0013_auth_lockout
Revises: 0012_phase6_comms_ppdb_hr
Create Date: 2026-12-10
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0013_auth_lockout"
down_revision = "0012_phase6_comms_ppdb_hr"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("users", sa.Column("failed_attempts", sa.Integer(), server_default="0", nullable=False))
    op.add_column("users", sa.Column("locked_until", sa.DateTime(timezone=True), nullable=True))

    op.create_table(
        "password_resets",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("user_id", sa.Uuid(), sa.ForeignKey("users.id"), nullable=False),
        sa.Column("token_hash", sa.String(64), nullable=False, unique=True),
        sa.Column("expires_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("used_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_password_resets_user_id", "password_resets", ["user_id"])

    op.execute("ALTER TABLE password_resets ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE password_resets FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY password_resets_org_isolation ON password_resets
  FOR ALL TO edulink_api
  USING (
    user_id IN (SELECT id FROM users WHERE organization_id = current_setting('app.current_organization', true)::uuid)
  )
""")


def downgrade() -> None:
    op.drop_table("password_resets")
    op.drop_column("users", "locked_until")
    op.drop_column("users", "failed_attempts")
