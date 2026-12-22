"""Versi DPA yang dikelola platform: satu baris aktif per versi.

Revision ID: 0012_dpa_versions
Revises: 0011_tenant_owner_phone

Portal (Filament) mengelola versi di sini: buat draf → terbitkan (status
active + effective_at) → versi lama archived. Penerimaan sekolah terikat
hash badan versi yang berlaku saat dicentang.
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0012_dpa_versions"
down_revision: str | None = "0011_tenant_owner_phone"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None

_V1_BODY = """Data Processing Agreement (DPA) EduLink v1.0
1. EduLink memproses data pribadi siswa, orang tua/wali, dan pendidik
   sebagai processor atas instruksi yayasan/sekolah (controller) sesuai
   UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi.
2. Data yang diproses: identitas siswa/wali/guru, data akademik, presensi
   (termasuk suara bila fitur presensi suara diaktifkan sekolah dengan
   consent yang tercatat), dan data keuangan SPP.
3. EduLink menjaga isolasi tenant (RLS per organisasi), masking PII pada
   log, retensi & purge terjadwal, dan hanya memakai sub-processor
   sebagaimana tercantum dalam daftar sub-processor yang dipublikasikan.
4. Insiden keamanan yang memengaruhi sekolah akan diberitahukan
   selambat-lambatnya 3x24 jam sejak diketahui.
5. Di akhir layanan, seluruh data tenant diekspor ke sekolah lalu dihapus
   dari sistem aktif sesuai jadwal retensi.
Penerimaan elektronik oleh pejabat berwenang yayasan dianggap setara
tanda tangan untuk perjanjian ini sampai ditandatangani versi cetak.
"""


def upgrade() -> None:
    op.create_table(
        "dpa_versions",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("version", sa.String(20), nullable=False, unique=True),
        sa.Column("title", sa.String(255), nullable=False),
        sa.Column("body", sa.Text(), nullable=False),
        sa.Column("status", sa.String(20), nullable=False, server_default="draft"),
        sa.Column("effective_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("created_by", sa.Uuid(), sa.ForeignKey("platform_users.id"), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    body_literal = "'" + _V1_BODY.replace("'", "''") + "'"
    op.execute(
        "INSERT INTO dpa_versions (id, version, title, body, status, effective_at) "
        f"VALUES (gen_random_uuid(), '1.0', 'Data Processing Agreement v1.0', {body_literal}, 'active', now())"
    )


def downgrade() -> None:
    op.drop_table("dpa_versions")
