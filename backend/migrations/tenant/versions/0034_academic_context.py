"""Konteks akademik reusable + index hot-path dashboard/jadwal.

- timetable_slots.semester_id nullable: slot boleh terikat semester tertentu;
  NULL berarti berlaku untuk seluruh tahun ajaran (kompatibel data lama).
- Index komposit untuk filter sekolah/tahun/semester dan query dashboard guru.

Revision ID: 0034_academic_context
Revises: 0033_announcement_class
Create Date: 2026-12-31
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0034_academic_context"
down_revision: str | None = "0033_announcement_class"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    op.add_column(
        "timetable_slots",
        sa.Column("semester_id", sa.Uuid(), sa.ForeignKey("semesters.id"), nullable=True),
    )
    op.create_index("ix_timetable_semester", "timetable_slots", ["semester_id"])
    op.create_index(
        "ix_timetable_school_teacher_day",
        "timetable_slots",
        ["school_id", "teacher_id", "day_of_week", "start_time"],
    )
    op.create_index(
        "ix_timetable_school_class_day",
        "timetable_slots",
        ["school_id", "class_id", "day_of_week", "start_time"],
    )
    op.create_index(
        "ix_classes_school_year",
        "classes",
        ["school_id", "academic_year_id"],
    )
    op.create_index(
        "ix_academic_years_school_active",
        "academic_years",
        ["school_id", "is_active"],
    )
    op.create_index(
        "ix_semesters_ay_active",
        "semesters",
        ["academic_year_id", "is_active"],
    )
    op.create_index(
        "ix_att_sessions_recorded_status",
        "attendance_sessions",
        ["recorded_by", "status"],
    )
    op.create_index(
        "ix_assessments_created_by",
        "assessments",
        ["created_by"],
    )


def downgrade() -> None:
    op.drop_index("ix_assessments_created_by", table_name="assessments")
    op.drop_index("ix_att_sessions_recorded_status", table_name="attendance_sessions")
    op.drop_index("ix_semesters_ay_active", table_name="semesters")
    op.drop_index("ix_academic_years_school_active", table_name="academic_years")
    op.drop_index("ix_classes_school_year", table_name="classes")
    op.drop_index("ix_timetable_school_class_day", table_name="timetable_slots")
    op.drop_index("ix_timetable_school_teacher_day", table_name="timetable_slots")
    op.drop_index("ix_timetable_semester", table_name="timetable_slots")
    op.drop_column("timetable_slots", "semester_id")
