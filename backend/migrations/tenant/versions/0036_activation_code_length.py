"""Widen activation_codes.code for platform-issued codes (EDU-XXXX-XXXX, 13 chars).

Platform-service activation codes use the dashed format; the tenant table
created in 0005 capped the column at varchar(12) for the legacy EDU+6hex
format. The FE/monolith activation completion path consumes platform-issued
codes, so the column must fit both formats.

Revision ID: 0036_activation_code_length
Revises: 0035_attendance_workflow
"""

from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision: str = "0036_activation_code_length"
down_revision: str | None = "0035_attendance_workflow"
branch_labels: str | list[str] | None = None
depends_on: str | list[str] | None = None


def upgrade() -> None:
    op.alter_column(
        "activation_codes",
        "code",
        existing_type=sa.String(length=12),
        type_=sa.String(length=32),
        existing_nullable=False,
    )


def downgrade() -> None:
    op.alter_column(
        "activation_codes",
        "code",
        existing_type=sa.String(length=32),
        type_=sa.String(length=12),
        existing_nullable=False,
    )
