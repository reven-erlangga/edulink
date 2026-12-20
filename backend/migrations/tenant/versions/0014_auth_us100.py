"""Auth US-100 hardening: activation_codes expiry + audit for reuse.

Revision ID: 0014_auth_us100
Revises: 0013_auth_lockout
Create Date: 2026-12-10
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0014_auth_us100"
down_revision = "0013_auth_lockout"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.add_column("activation_codes", sa.Column("expires_at", sa.DateTime(timezone=True), nullable=True))
    # default 7 hari untuk row lama + baru (plans/10 §10.3, US-04 AC3)
    op.execute("UPDATE activation_codes SET expires_at = created_at + interval '7 days' WHERE expires_at IS NULL")
    op.create_index("ix_activation_codes_code", "activation_codes", ["code"], unique=False)
    op.create_index("ix_activation_codes_status", "activation_codes", ["status"], unique=False)


def downgrade() -> None:
    op.drop_index("ix_activation_codes_status", table_name="activation_codes")
    op.drop_index("ix_activation_codes_code", table_name="activation_codes")
    op.drop_column("activation_codes", "expires_at")
