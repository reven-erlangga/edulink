"""Nomor ponsel admin sekolah pada katalog tenant (untuk undangan portal).

Revision ID: 0011_tenant_owner_phone
Revises: 0010_tenant_suspend_reason
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0011_tenant_owner_phone"
down_revision: str | None = "0010_tenant_suspend_reason"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    op.add_column("tenants", sa.Column("owner_phone", sa.String(30), nullable=True))


def downgrade() -> None:
    op.drop_column("tenants", "owner_phone")
