"""Lampiran file pada tugas (teacher app: guru melampirkan berkas saat membuat tugas).

`assignments.attachment_url` menunjuk objek `/media/object/materials/...`
hasil `/uploads/material`. Nullable — tugas lama tetap valid.
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0031_assignment_attachment"
down_revision: str | None = "0030_curriculum_periods"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    op.add_column("assignments", sa.Column("attachment_url", sa.Text(), nullable=True))


def downgrade() -> None:
    op.drop_column("assignments", "attachment_url")
