"""CBT / ujian daring + proctoring browser (plans/32).

Revision ID: 0025_cbt_exam
Revises: 0024_attendance_automation
Create Date: 2026-12-20
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects import postgresql

revision = "0025_cbt_exam"
down_revision = "0024_attendance_automation"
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
        "exams",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("class_id", sa.Uuid(), sa.ForeignKey("classes.id"), nullable=False),
        sa.Column("subject_id", sa.Uuid(), sa.ForeignKey("subjects.id"), nullable=True),
        sa.Column("created_by", sa.Uuid(), sa.ForeignKey("users.id"), nullable=False),
        sa.Column("title", sa.String(200), nullable=False),
        sa.Column("description", sa.Text(), nullable=True),
        sa.Column("start_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("end_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("duration_minutes", sa.Integer(), nullable=False),
        sa.Column("shuffle_questions", sa.Boolean(), nullable=False, server_default=sa.text("false")),
        sa.Column("shuffle_options", sa.Boolean(), nullable=False, server_default=sa.text("false")),
        sa.Column("show_result", sa.Boolean(), nullable=False, server_default=sa.text("true")),
        sa.Column("proctoring_enabled", sa.Boolean(), nullable=False, server_default=sa.text("true")),
        sa.Column("tab_switch_detection", sa.Boolean(), nullable=False, server_default=sa.text("true")),
        sa.Column("fullscreen_required", sa.Boolean(), nullable=False, server_default=sa.text("false")),
        sa.Column("block_copy_paste", sa.Boolean(), nullable=False, server_default=sa.text("true")),
        sa.Column("max_violations", sa.Integer(), nullable=True),
        sa.Column("status", sa.String(20), nullable=False, server_default="draft"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.CheckConstraint("status IN ('draft','published','closed')", name="ck_exams_status"),
        sa.CheckConstraint("duration_minutes >= 1", name="ck_exams_duration"),
        sa.CheckConstraint("max_violations IS NULL OR max_violations >= 0", name="ck_exams_max_violations"),
        sa.CheckConstraint("end_at > start_at", name="ck_exams_window"),
    )
    op.create_index("ix_exams_school_class", "exams", ["school_id", "class_id"])
    op.create_index("ix_exams_status_start", "exams", ["status", "start_at"])
    _enable_school_rls("exams")

    op.create_table(
        "exam_questions",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("exam_id", sa.Uuid(), sa.ForeignKey("exams.id", ondelete="CASCADE"), nullable=False),
        sa.Column("question_type", sa.String(30), nullable=False, server_default="multiple_choice"),
        sa.Column("prompt", sa.Text(), nullable=False),
        sa.Column("points", sa.Numeric(6, 2), nullable=False, server_default="1"),
        sa.Column("position", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.CheckConstraint("points > 0", name="ck_exam_questions_points"),
        sa.CheckConstraint("question_type IN ('multiple_choice')", name="ck_exam_questions_type"),
    )
    op.create_index("ix_exam_questions_exam", "exam_questions", ["exam_id", "position"])
    _enable_school_rls("exam_questions")

    op.create_table(
        "exam_options",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("question_id", sa.Uuid(), sa.ForeignKey("exam_questions.id", ondelete="CASCADE"), nullable=False),
        sa.Column("label", sa.Text(), nullable=False),
        sa.Column("is_correct", sa.Boolean(), nullable=False, server_default=sa.text("false")),
        sa.Column("position", sa.Integer(), nullable=False, server_default="0"),
    )
    op.create_index("ix_exam_options_question", "exam_options", ["question_id", "position"])
    _enable_school_rls("exam_options")

    op.create_table(
        "exam_attempts",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("exam_id", sa.Uuid(), sa.ForeignKey("exams.id", ondelete="CASCADE"), nullable=False),
        sa.Column("student_id", sa.Uuid(), sa.ForeignKey("students.id"), nullable=False),
        sa.Column("status", sa.String(20), nullable=False, server_default="in_progress"),
        sa.Column("started_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("expires_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("submitted_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("score", sa.Numeric(8, 2), nullable=True),
        sa.Column("max_score", sa.Numeric(8, 2), nullable=True),
        sa.Column("violation_count", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("last_seen_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("submit_reason", sa.String(40), nullable=True),
        sa.Column("question_order", postgresql.JSONB(), nullable=False, server_default=sa.text("'[]'::jsonb")),
        sa.Column("option_orders", postgresql.JSONB(), nullable=False, server_default=sa.text("'{}'::jsonb")),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.CheckConstraint("status IN ('in_progress','submitted','auto_submitted')", name="ck_exam_attempts_status"),
        sa.UniqueConstraint("exam_id", "student_id", name="uq_exam_attempts_exam_student"),
    )
    op.create_index("ix_exam_attempts_exam", "exam_attempts", ["exam_id", "status"])
    _enable_school_rls("exam_attempts")

    op.create_table(
        "exam_answers",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("attempt_id", sa.Uuid(), sa.ForeignKey("exam_attempts.id", ondelete="CASCADE"), nullable=False),
        sa.Column("question_id", sa.Uuid(), sa.ForeignKey("exam_questions.id", ondelete="CASCADE"), nullable=False),
        sa.Column("option_id", sa.Uuid(), sa.ForeignKey("exam_options.id", ondelete="SET NULL"), nullable=True),
        sa.Column("is_correct", sa.Boolean(), nullable=True),
        sa.Column("score", sa.Numeric(6, 2), nullable=True),
        sa.Column("answered_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.UniqueConstraint("attempt_id", "question_id", name="uq_exam_answers_attempt_question"),
    )
    op.create_index("ix_exam_answers_attempt", "exam_answers", ["attempt_id"])
    _enable_school_rls("exam_answers")

    op.create_table(
        "exam_events",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("attempt_id", sa.Uuid(), sa.ForeignKey("exam_attempts.id", ondelete="CASCADE"), nullable=False),
        sa.Column("event_type", sa.String(40), nullable=False),
        sa.Column("counted", sa.Boolean(), nullable=False, server_default=sa.text("false")),
        sa.Column("client_ts", sa.DateTime(timezone=True), nullable=True),
        sa.Column("question_id", sa.Uuid(), nullable=True),
        sa.Column("metadata", postgresql.JSONB(), nullable=False, server_default=sa.text("'{}'::jsonb")),
        sa.Column("occurred_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_exam_events_attempt", "exam_events", ["attempt_id", "occurred_at"])
    _enable_school_rls("exam_events")


def downgrade() -> None:
    op.drop_table("exam_events")
    op.drop_table("exam_answers")
    op.drop_table("exam_attempts")
    op.drop_table("exam_options")
    op.drop_table("exam_questions")
    op.drop_table("exams")
