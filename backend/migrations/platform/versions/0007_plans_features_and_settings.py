"""Add features, settings, is_public, sort_order to plans (plans/17 §17.4)

Revision ID: 0007_plans_features
Revises: 0006_subscriptions_billing
Create Date: 2026-11-06
"""
from __future__ import annotations

import json
import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "0007_plans_features"
down_revision = "0006_subscriptions_billing"
branch_labels = None
depends_on = None

DEFAULT_MODULES = [
    "attendance",
    "grades",
    "billing",
    "timetable",
    "announcements",
    "assignments",
    "ppdb",
    "wa_broadcast",
    "library",
    "hr",
    "cbt",
    "custom_domain",
    "org_multi_school",
]

BASIC_FEATURES = {m: (m in {"attendance", "grades", "billing", "timetable", "announcements"}) for m in DEFAULT_MODULES}
STANDARD_FEATURES = {m: (m in {"attendance", "grades", "billing", "timetable", "announcements", "assignments", "ppdb", "wa_broadcast", "org_multi_school"}) for m in DEFAULT_MODULES}
PREMIUM_FEATURES = {m: (m in {"attendance", "grades", "billing", "timetable", "announcements", "assignments", "ppdb", "wa_broadcast", "library", "hr", "custom_domain", "org_multi_school"}) for m in DEFAULT_MODULES}
ENTERPRISE_FEATURES = {m: True for m in DEFAULT_MODULES}


def upgrade() -> None:
    op.add_column("plans", sa.Column("features", JSONB, server_default=sa.text("'{}'::jsonb"), nullable=False))
    op.add_column("plans", sa.Column("settings", JSONB, server_default=sa.text("'{}'::jsonb"), nullable=False))
    op.add_column("plans", sa.Column("is_public", sa.Boolean, server_default=sa.text("true"), nullable=False))
    op.add_column("plans", sa.Column("sort_order", sa.Integer, server_default=sa.text("0"), nullable=False))

    # Backfill default features & sort_order untuk data existing
    bind = op.get_bind()
    bind.execute(
        sa.text("UPDATE plans SET features = :f, sort_order = 1 WHERE code = 'basic'"),
        {"f": json.dumps(BASIC_FEATURES)},
    )
    bind.execute(
        sa.text("UPDATE plans SET features = :f, sort_order = 2 WHERE code = 'standard'"),
        {"f": json.dumps(STANDARD_FEATURES)},
    )
    bind.execute(
        sa.text("UPDATE plans SET features = :f, sort_order = 3 WHERE code = 'premium'"),
        {"f": json.dumps(PREMIUM_FEATURES)},
    )
    bind.execute(
        sa.text("UPDATE plans SET features = :f, sort_order = 4 WHERE code = 'enterprise'"),
        {"f": json.dumps(ENTERPRISE_FEATURES)},
    )


def downgrade() -> None:
    op.drop_column("plans", "sort_order")
    op.drop_column("plans", "is_public")
    op.drop_column("plans", "settings")
    op.drop_column("plans", "features")
