"""user_invitations (tenant) — plans/25 U2/U3 (undangan + aktivasi).

Revision ID: 0007_user_management
Revises: 0006_user_roles_parent_null
Create Date: 2026-11-07
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0007_user_management"
down_revision = "0006_user_roles_parent_null"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "user_invitations",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=True),
        sa.Column("full_name", sa.String(255), nullable=False),
        sa.Column("email", sa.String(255), nullable=True),
        sa.Column("phone", sa.String(30), nullable=True),
        sa.Column("role", sa.String(30), nullable=False),
        sa.Column("token", sa.String(64), nullable=False, unique=True),
        sa.Column("expires_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("used_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("status", sa.String(20), server_default="pending", nullable=False),
        sa.Column("invited_by", sa.Uuid(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("created_user_id", sa.Uuid(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_user_invitations_org", "user_invitations", ["organization_id", "created_at"])
    op.create_index("ix_user_invitations_token", "user_invitations", ["token"], unique=True)

    op.execute("ALTER TABLE user_invitations ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE user_invitations FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY user_invitations_org_isolation ON user_invitations
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid)
""")


def downgrade() -> None:
    op.drop_table("user_invitations")