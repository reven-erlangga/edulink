"""Lampiran pesan chat grup kelas (file/gambar).

Revision ID: 0023_chat_attachments
Revises: 0022_class_chat
Create Date: 2026-12-20
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0023_chat_attachments"
down_revision = "0022_class_chat"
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
        "chat_attachments",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("room_id", sa.Uuid(), sa.ForeignKey("chat_rooms.id", ondelete="CASCADE"), nullable=False),
        sa.Column("message_id", sa.Uuid(), sa.ForeignKey("chat_messages.id", ondelete="CASCADE"), nullable=False),
        sa.Column("url", sa.Text(), nullable=False),
        sa.Column("name", sa.String(200), nullable=False),
        sa.Column("mime", sa.String(120), nullable=False),
        sa.Column("size_bytes", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_chat_attachments_message", "chat_attachments", ["message_id"])
    _enable_school_rls("chat_attachments")


def downgrade() -> None:
    op.drop_table("chat_attachments")
