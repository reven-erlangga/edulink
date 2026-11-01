"""tenants.db_name tidak lagi unique — pooled/hybrid (R10) boleh banyak org
menunjuk 1 db (`edulink_tenant`). Subdomain tetap unique.

Revision ID: 0005_tenants_db_nonunique
Revises: 0003_tenants_registry
Create Date: 2026-11-01
"""
from __future__ import annotations

from alembic import op

revision = "0005_tenants_db_nonunique"
down_revision = "0003_tenants_registry"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.drop_index("ix_tenants_status", table_name="tenants")
    op.create_index("ix_tenants_status", "tenants", ["status"])
    # unique constraint langsung di TABLE (bukan via index) — index-nya default-nya perlu ditolong juga
    op.execute('ALTER TABLE tenants DROP CONSTRAINT IF EXISTS uq_tenants_db_name')
    op.execute('DROP INDEX IF EXISTS uq_tenants_db_name')
    op.execute('CREATE INDEX ix_tenants_db_name ON tenants (db_name)')


def downgrade() -> None:
    op.execute('DROP INDEX IF EXISTS ix_tenants_db_name')
    op.execute('ALTER TABLE tenants ADD CONSTRAINT tenants_db_name_key UNIQUE (db_name)')
    op.drop_index("ix_tenants_status", table_name="tenants")
    op.create_index("ix_tenants_status", "tenants", ["status"])
