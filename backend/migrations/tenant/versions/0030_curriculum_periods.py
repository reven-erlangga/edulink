"""Manajemen kurikulum + periode pembelajaran.

- Seed owner `curricula`: K13 & Merdeka per jenjang (SD/SMP/SMA/SMK), idempoten.
- `academic_years.curriculum_code` — kurikulum yang dipilih per tahun ajaran
  (= per jenjang, karena kode kurikulum sudah per jenjang). Nullable agar
  tahun ajaran lama (pra-fitur) tetap valid; tanpa FK keras supaya rename
  kode di masa depan tidak memecah data historis.
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0030_curriculum_periods"
down_revision: str | None = "0029_column_renames"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None

SEED = [
    ("K13-SD", "Kurikulum 2013 — SD/MI", "K13 jenjang SD/MI (kelas 1–6)."),
    ("K13-SMP", "Kurikulum 2013 — SMP/MTs", "K13 jenjang SMP/MTs (kelas 7–9)."),
    ("K13-SMA", "Kurikulum 2013 — SMA/MA", "K13 jenjang SMA/MA (kelas 10–12)."),
    ("K13-SMK", "Kurikulum 2013 — SMK/MAK", "K13 jenjang SMK/MAK (kelas 10–12 + kejuruan)."),
    ("MERDEKA-SD", "Kurikulum Merdeka — SD/MI", "Merdeka jenjang SD/MI (Fase A–C)."),
    ("MERDEKA-SMP", "Kurikulum Merdeka — SMP/MTs", "Merdeka jenjang SMP/MTs (Fase D)."),
    ("MERDEKA-SMA", "Kurikulum Merdeka — SMA/MA", "Merdeka jenjang SMA/MA (Fase E–F)."),
    ("MERDEKA-SMK", "Kurikulum Merdeka — SMK/MAK", "Merdeka jenjang SMK/MAK (Fase E–F + kejuruan)."),
]


def upgrade() -> None:
    op.add_column("academic_years", sa.Column("curriculum_code", sa.String(30), nullable=True))
    op.create_index("ix_ay_curriculum_code", "academic_years", ["curriculum_code"])
    for code, name, desc in SEED:
        op.execute(
            sa.text(
                "INSERT INTO curricula (code, name, description, is_active) VALUES (:c,:n,:d,true) "
                "ON CONFLICT (code) DO NOTHING"
            ).bindparams(c=code, n=name, d=desc)
        )


def downgrade() -> None:
    op.drop_index("ix_ay_curriculum_code", table_name="academic_years")
    op.drop_column("academic_years", "curriculum_code")
    for code, _, _ in SEED:
        op.execute(sa.text("DELETE FROM curricula WHERE code = :c").bindparams(c=code))
