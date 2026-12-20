"""Data master completion: student import jobs ledger (plans/06 Fase 2, US-11).

Revision ID: 0015_import_jobs
Revises: 0014_auth_us100
Create Date: 2026-12-10
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects import postgresql

revision = "0015_import_jobs"
down_revision = "0014_auth_us100"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "student_import_jobs",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=True),
        sa.Column("academic_year_id", sa.Uuid(), sa.ForeignKey("academic_years.id"), nullable=True),
        sa.Column("filename", sa.String(255), nullable=True),
        sa.Column("status", sa.String(20), nullable=False, server_default="completed"),
        sa.Column("total", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("created_count", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("updated_count", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("skipped_count", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("duplicate_mode", sa.String(10), nullable=False, server_default="skip"),
        sa.Column("errors_json", postgresql.JSONB(), nullable=False, server_default="[]"),
        sa.Column("created_by", sa.Uuid(), sa.ForeignKey("users.id"), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_import_jobs_org", "student_import_jobs", ["organization_id", "created_at"])

    op.execute("ALTER TABLE student_import_jobs ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE student_import_jobs FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY student_import_jobs_org_isolation ON student_import_jobs
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid)
""")
    # NIS lookup cepat untuk validasi duplikat saat preview/confirm
    op.execute("CREATE INDEX IF NOT EXISTS ix_students_org_nis ON students (organization_id, nis)")


def downgrade() -> None:
    op.drop_table("student_import_jobs")
    op.execute("DROP INDEX IF EXISTS ix_students_org_nis")
