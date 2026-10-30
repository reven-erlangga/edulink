"""user_sessions + audit_logs (tenant) — plans/04 §4.3 (Fase 1 auth)

Revision ID: 0003_auth
Revises: 0002_config_engine
Create Date: 2026-10-30
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "0003_auth"
down_revision = "0002_config_engine"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "user_sessions",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("user_id", sa.Uuid(), sa.ForeignKey("users.id"), nullable=False),
        sa.Column("refresh_hash", sa.String(64), nullable=False, unique=True),  # sha256 hex
        sa.Column("device", sa.String(255)),
        sa.Column("ip", sa.String(45)),
        sa.Column("user_agent", sa.Text),
        sa.Column("expires_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("revoked_at", sa.DateTime(timezone=True)),
        # deteksi reuse: token yang sudah di-rotate TAPI dipakai lagi
        sa.Column("rotated_from", sa.Uuid, sa.ForeignKey("user_sessions.id")),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_user_sessions_user_id", "user_sessions", ["user_id"])

    op.create_table(
        "audit_logs",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("action", sa.String(100), nullable=False),  # auth.login | role.assign | ...
        sa.Column("actor_user_id", sa.Uuid, sa.ForeignKey("users.id")),
        sa.Column("organization_id", sa.Uuid, sa.ForeignKey("organizations.id")),
        sa.Column("school_id", sa.Uuid, sa.ForeignKey("schools.id")),
        sa.Column("entity_type", sa.String(60)),
        sa.Column("entity_id", sa.Uuid),
        sa.Column("before", JSONB),
        sa.Column("after", JSONB),
        sa.Column("meta", JSONB),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_audit_logs_created_at", "audit_logs", ["created_at"])
    op.create_index("ix_audit_logs_action", "audit_logs", ["action"])
    op.create_index("ix_audit_logs_org", "audit_logs", ["organization_id", "created_at"])

    op.execute("ALTER TABLE user_sessions ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE user_sessions FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY user_sessions_org_isolation ON user_sessions
  FOR ALL TO edulink_api
  USING (
    user_id IN (SELECT id FROM users WHERE organization_id = current_setting('app.current_organization', true)::uuid)
  )
""")
    op.execute("ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY audit_org_isolation ON audit_logs
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid)
""")


def downgrade() -> None:
    op.drop_table("audit_logs")
    op.drop_table("user_sessions")
