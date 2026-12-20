"""Video pembelajaran (HLS) + lampiran materi di object storage (MinIO).

Revision ID: 0026_learning_videos
Revises: 0025_cbt_exam
Create Date: 2026-12-20
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects import postgresql

revision = "0026_learning_videos"
down_revision = "0025_cbt_exam"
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
        "learning_videos",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("class_id", sa.Uuid(), sa.ForeignKey("classes.id"), nullable=False),
        sa.Column("subject_id", sa.Uuid(), sa.ForeignKey("subjects.id"), nullable=True),
        sa.Column("teacher_id", sa.Uuid(), sa.ForeignKey("users.id"), nullable=False),
        sa.Column("title", sa.String(200), nullable=False),
        sa.Column("description", sa.Text(), nullable=True),
        sa.Column("original_filename", sa.String(255), nullable=True),
        sa.Column("source_mime", sa.String(100), nullable=True),
        sa.Column("source_key", sa.Text(), nullable=False),
        sa.Column("status", sa.String(20), nullable=False, server_default="processing"),
        sa.Column("error_message", sa.Text(), nullable=True),
        sa.Column("duration_seconds", sa.Numeric(10, 3), nullable=True),
        sa.Column("width", sa.Integer(), nullable=True),
        sa.Column("height", sa.Integer(), nullable=True),
        sa.Column("size_bytes", sa.BigInteger(), nullable=False, server_default="0"),
        sa.Column("hls_prefix", sa.Text(), nullable=True),
        sa.Column("thumbnail_key", sa.Text(), nullable=True),
        sa.Column(
            "renditions",
            postgresql.JSONB(),
            nullable=False,
            server_default=sa.text("'[]'::jsonb"),
        ),
        sa.Column("segments_count", sa.Integer(), nullable=False, server_default="0"),
        sa.Column("segment_seconds", sa.Integer(), nullable=False, server_default="6"),
        sa.Column("processing_ms", sa.Integer(), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.CheckConstraint(
            "status IN ('processing','ready','failed')", name="ck_learning_videos_status"
        ),
    )
    op.create_index("ix_learning_videos_class", "learning_videos", ["class_id", "created_at"])
    op.create_index("ix_learning_videos_status", "learning_videos", ["status"])
    _enable_school_rls("learning_videos")

    op.add_column(
        "class_materials",
        sa.Column(
            "video_id",
            sa.Uuid(),
            sa.ForeignKey("learning_videos.id", ondelete="SET NULL", name="fk_class_materials_video"),
            nullable=True,
        ),
    )
    op.create_index("ix_class_materials_video", "class_materials", ["video_id"])

    op.create_table(
        "material_attachments",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("material_id", sa.Uuid(), sa.ForeignKey("class_materials.id", ondelete="CASCADE"), nullable=False),
        sa.Column("key", sa.Text(), nullable=False),
        sa.Column("name", sa.String(255), nullable=False),
        sa.Column("mime", sa.String(120), nullable=False),
        sa.Column("size_bytes", sa.BigInteger(), nullable=False, server_default="0"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_material_attachments_material", "material_attachments", ["material_id"])
    _enable_school_rls("material_attachments")


def downgrade() -> None:
    op.drop_table("material_attachments")
    op.drop_index("ix_class_materials_video", table_name="class_materials")
    op.drop_constraint("fk_class_materials_video", "class_materials", type_="foreignkey")
    op.drop_column("class_materials", "video_id")
    op.drop_table("learning_videos")
