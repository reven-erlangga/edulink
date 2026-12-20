"""Attendance record uniqueness — submit_attendance mengasumsikan upsert
per (session_id, student_id) tetapi tabel tidak punya constraint tersebut
sehingga ON CONFLICT selalu gagal (temuan plans/30 Fase 3).

Revision ID: 0018_attendance_record_unique
Revises: 0017_finance_runs
Create Date: 2026-12-19
"""
from __future__ import annotations

from alembic import op

revision = "0018_attendance_record_unique"
down_revision = "0017_finance_runs"
branch_labels = None
depends_on = None


def upgrade() -> None:
    # Bersihkan duplikat lama bila ada (pertahankan baris terbaru per pasangan).
    op.execute(
        """
        DELETE FROM attendance_records a
        USING attendance_records b
        WHERE a.session_id = b.session_id
          AND a.student_id = b.student_id
          AND a.ctid < b.ctid
        """
    )
    op.create_unique_constraint(
        "uq_attendance_record",
        "attendance_records",
        ["session_id", "student_id"],
    )


def downgrade() -> None:
    op.drop_constraint("uq_attendance_record", "attendance_records", type_="unique")
