"""timetable_slots (tenant) — plans/02 D3 (jadwal pelajaran).

Revision ID: 0009_timetable
Revises: 0008_attendance_grades
Create Date: 2026-11-07
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0009_timetable"
down_revision = "0008_attendance_grades"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "timetable_slots",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("class_id", sa.Uuid(), sa.ForeignKey("classes.id"), nullable=False),
        sa.Column("subject_id", sa.Uuid(), nullable=True),
        sa.Column("teacher_id", sa.Uuid(), nullable=True),
        sa.Column("day_of_week", sa.Integer(), nullable=False),  # 0=Senin..6=Minggu
        sa.Column("start_time", sa.String(5), nullable=False),   # HH:MM
        sa.Column("end_time", sa.String(5), nullable=False),
        sa.Column("room", sa.String(60), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_timetable_class_day", "timetable_slots", ["class_id", "day_of_week"])

    op.execute("ALTER TABLE timetable_slots ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE timetable_slots FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY timetable_org_isolation ON timetable_slots
  FOR ALL TO edulink_api
  USING (school_id IN (SELECT id FROM schools WHERE organization_id = current_setting('app.current_organization', true)::uuid))
""")


def downgrade() -> None:
    op.drop_table("timetable_slots")