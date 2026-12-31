"""Schedule-based attendance: lesson period, edit reasons + history, attachments.

- attendance_sessions: `timetable_slot_id`, `period_start_at`, `period_end_at`
  (lesson period snapshot from timetable → editing after the lesson requires a reason).
- attendance_records: `arrived_at`, `edited_by`, `edited_at`.
- attendance_record_attachments: supporting photo/file (e.g. late letter).
- model_histories: generic history table (morph `model_type` + `model_id`,
  `action` created/updated/deleted, `changes` jsonb, `meta` jsonb with
  `reason` for backward compatibility) — reusable across models.

Revision ID: 0035_attendance_workflow
Revises: 0034_academic_context
Create Date: 2026-12-31
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects import postgresql

revision: str = "0035_attendance_workflow"
down_revision: str | None = "0034_academic_context"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def _rls(table: str, using: str) -> None:
    op.execute(f"ALTER TABLE {table} ENABLE ROW LEVEL SECURITY")
    op.execute(f"ALTER TABLE {table} FORCE ROW LEVEL SECURITY")
    op.execute(
        f"CREATE POLICY {table}_org_isolation ON {table} FOR ALL TO edulink_api USING ({using})"
    )


def upgrade() -> None:
    # ── Attendance sessions: timetable slot link + lesson period (UTC) ──
    op.add_column(
        "attendance_sessions",
        sa.Column("timetable_slot_id", sa.Uuid(), nullable=True),
    )
    op.create_foreign_key(
        "fk_attendance_sessions_timetable_slot",
        "attendance_sessions",
        "timetable_slots",
        ["timetable_slot_id"],
        ["id"],
        ondelete="SET NULL",
    )
    op.add_column(
        "attendance_sessions",
        sa.Column("period_start_at", sa.DateTime(timezone=True), nullable=True),
    )
    op.add_column(
        "attendance_sessions",
        sa.Column("period_end_at", sa.DateTime(timezone=True), nullable=True),
    )
    op.create_index("ix_att_sessions_slot", "attendance_sessions", ["timetable_slot_id"])

    # ── Attendance records: arrival time + last editor/timestamp ──
    op.add_column(
        "attendance_records",
        sa.Column("arrived_at", sa.DateTime(timezone=True), nullable=True),
    )
    op.add_column(
        "attendance_records",
        sa.Column("edited_by", sa.Uuid(), nullable=True),
    )
    op.add_column(
        "attendance_records",
        sa.Column("edited_at", sa.DateTime(timezone=True), nullable=True),
    )
    op.create_foreign_key(
        "fk_attendance_records_edited_by_users",
        "attendance_records",
        "users",
        ["edited_by"],
        ["id"],
        ondelete="SET NULL",
    )

    # ── Evidence attachments (late letters, etc.) ──
    op.create_table(
        "attendance_record_attachments",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column(
            "organization_id",
            sa.Uuid(),
            sa.ForeignKey("organizations.id", ondelete="CASCADE"),
            nullable=False,
        ),
        sa.Column(
            "school_id",
            sa.Uuid(),
            sa.ForeignKey("schools.id", ondelete="CASCADE"),
            nullable=False,
        ),
        sa.Column(
            "record_id",
            sa.Uuid(),
            sa.ForeignKey("attendance_records.id", ondelete="CASCADE"),
            nullable=False,
        ),
        sa.Column("storage_key", sa.Text(), nullable=False),
        sa.Column("file_name", sa.String(255), nullable=True),
        sa.Column("mime_type", sa.String(100), nullable=True),
        sa.Column("size_bytes", sa.Integer(), nullable=True),
        sa.Column(
            "uploaded_by",
            sa.Uuid(),
            sa.ForeignKey("users.id", ondelete="SET NULL"),
            nullable=True,
        ),
        sa.Column(
            "created_at",
            sa.DateTime(timezone=True),
            server_default=sa.func.now(),
            nullable=False,
        ),
        sa.Column("deleted_at", sa.DateTime(timezone=True), nullable=True),
    )
    op.create_index(
        "ix_att_attachments_record", "attendance_record_attachments", ["record_id"]
    )
    _rls(
        "attendance_record_attachments",
        "school_id = ANY (app_accessible_schools()) "
        "AND organization_id = app_setting_uuid('app.current_organization')",
    )

    # ── Generic (morph) history — reusable for all models ──
    op.create_table(
        "model_histories",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column(
            "organization_id",
            sa.Uuid(),
            sa.ForeignKey("organizations.id", ondelete="CASCADE"),
            nullable=False,
        ),
        sa.Column(
            "school_id",
            sa.Uuid(),
            sa.ForeignKey("schools.id", ondelete="CASCADE"),
            nullable=True,
        ),
        sa.Column("model_type", sa.String(80), nullable=False),
        sa.Column("model_id", sa.Uuid(), nullable=False),
        sa.Column("action", sa.String(20), nullable=False),
        sa.Column(
            "changes", postgresql.JSONB(), nullable=False, server_default=sa.text("'{}'::jsonb")
        ),
        sa.Column(
            "meta", postgresql.JSONB(), nullable=False, server_default=sa.text("'{}'::jsonb")
        ),
        sa.Column(
            "actor_user_id",
            sa.Uuid(),
            sa.ForeignKey("users.id", ondelete="SET NULL"),
            nullable=True,
        ),
        sa.Column(
            "created_at",
            sa.DateTime(timezone=True),
            server_default=sa.func.now(),
            nullable=False,
        ),
        sa.CheckConstraint(
            "action IN ('created','updated','deleted')",
            name="ck_model_histories_action",
        ),
    )
    op.create_index(
        "ix_model_histories_model",
        "model_histories",
        ["model_type", "model_id", "created_at"],
    )
    op.create_index(
        "ix_model_histories_school", "model_histories", ["school_id", "created_at"]
    )
    _rls(
        "model_histories",
        "organization_id = app_setting_uuid('app.current_organization') "
        "AND (school_id IS NULL OR school_id = ANY (app_accessible_schools()))",
    )


def downgrade() -> None:
    op.drop_table("model_histories")
    op.drop_table("attendance_record_attachments")
    op.drop_constraint(
        "fk_attendance_records_edited_by_users", "attendance_records", type_="foreignkey"
    )
    op.drop_column("attendance_records", "edited_at")
    op.drop_column("attendance_records", "edited_by")
    op.drop_column("attendance_records", "arrived_at")
    op.drop_index("ix_att_sessions_slot", table_name="attendance_sessions")
    op.drop_column("attendance_sessions", "period_end_at")
    op.drop_column("attendance_sessions", "period_start_at")
    op.drop_constraint(
        "fk_attendance_sessions_timetable_slot", "attendance_sessions", type_="foreignkey"
    )
    op.drop_column("attendance_sessions", "timetable_slot_id")
