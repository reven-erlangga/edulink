"""Alasan suspend tenant (ditulis portal saat hentikan akses sekolah).

Revision ID: 0010_tenant_suspend_reason
Revises: 0009_shield_rbac_invitations
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0010_tenant_suspend_reason"
down_revision: str | None = "0009_shield_rbac_invitations"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    op.add_column("tenants", sa.Column("suspend_reason", sa.Text(), nullable=True))


def downgrade() -> None:
    op.drop_column("tenants", "suspend_reason")
