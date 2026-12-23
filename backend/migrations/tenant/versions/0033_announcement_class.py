"""Pengumuman per kelas (hierarki guru -> siswa/orang tua kelas diajar).

Kolom class_id nullable: NULL = berlaku org/sekolah sesuai audience;
terisi = hanya untuk kelas itu (dipakai hierarki guru).
Revision ID: 0033_announcement_class
Revises: 0032_dpa_acceptances
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0033_announcement_class"
down_revision: str | None = "0032_dpa_acceptances"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    op.add_column(
        "announcements",
        sa.Column("class_id", sa.Uuid(), sa.ForeignKey("classes.id"), nullable=True),
    )
    op.create_index("ix_announcements_class", "announcements", ["class_id"])


def downgrade() -> None:
    op.drop_index("ix_announcements_class", table_name="announcements")
    op.drop_column("announcements", "class_id")
