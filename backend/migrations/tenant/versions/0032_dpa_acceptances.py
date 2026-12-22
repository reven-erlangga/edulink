"""Bukti penerimaan DPA elektronik per organisasi (Fase 1A #11).

Satu baris per penerimaan oleh owner/admin yayasan: versi DPA, hash dokumen
yang disetujui, pengguna, dan waktu — artefak "tanda tangan" elektronik
yang dapat diaudit, menggantikan formulir kertas untuk pilot.
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0032_dpa_acceptances"
down_revision: str | None = "0031_assignment_attachment"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    op.create_table(
        "dpa_acceptances",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("user_id", sa.Uuid(), sa.ForeignKey("users.id"), nullable=False),
        sa.Column("dpa_version", sa.String(20), nullable=False),
        sa.Column("document_hash", sa.String(64), nullable=False),
        sa.Column("ip_address", sa.String(64), nullable=True),
        sa.Column("accepted_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.execute("ALTER TABLE dpa_acceptances ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE dpa_acceptances FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY dpa_acceptances_org_isolation ON dpa_acceptances
  FOR ALL TO edulink_api
  USING (organization_id = app_setting_uuid('app.current_organization'))
""")


def downgrade() -> None:
    op.drop_table("dpa_acceptances")
