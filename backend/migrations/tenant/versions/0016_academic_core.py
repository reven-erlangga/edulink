"""Academic core: session submit state + assessment category/max_score/remedial link.

Revision ID: 0016_academic_core
Revises: 0015_import_jobs
Create Date: 2026-12-10
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0016_academic_core"
down_revision = "0015_import_jobs"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("attendance_sessions",
                  sa.Column("status", sa.String(20), nullable=False, server_default="draft"))
    op.add_column("attendance_sessions",
                  sa.Column("submitted_at", sa.DateTime(timezone=True), nullable=True))
    op.create_index("ix_att_session_class_status", "attendance_sessions", ["class_id", "status"])

    op.add_column("assessments",
                  sa.Column("category", sa.String(20), nullable=False, server_default="daily"))
    op.add_column("assessments",
                  sa.Column("max_score", sa.Numeric(5, 2), nullable=False, server_default="100"))
    op.add_column("assessments",
                  sa.Column("parent_assessment_id", sa.Uuid(), sa.ForeignKey("assessments.id"), nullable=True))
    op.create_index("ix_assessments_parent", "assessments", ["parent_assessment_id"])


def downgrade() -> None:
    op.drop_index("ix_assessments_parent", table_name="assessments")
    op.drop_column("assessments", "parent_assessment_id")
    op.drop_column("assessments", "max_score")
    op.drop_column("assessments", "category")
    op.drop_index("ix_att_session_class_status", table_name="attendance_sessions")
    op.drop_column("attendance_sessions", "submitted_at")
    op.drop_column("attendance_sessions", "status")
