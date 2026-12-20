"""Rename kolom generik → nama deskriptif (plans/33 §database, lockstep deploy).

Kolom berisiko rendah dengan deploy lockstep (kode + migrasi dalam satu rilis
terkoordinasi, §\"Migrasi penamaan kolom\" strategi 2): rename langsung
`ALTER TABLE ... RENAME COLUMN`, reversible via downgrade.

Rename:
- config_registry.key      → config_key      (PK)
- config_registry."group"  → config_group
- config_overrides.key     → config_key      (FK → config_registry.config_key)
- config_overrides.value   → config_value
- exam_events.metadata     → event_details
- staff_tasks.metadata     → task_details
- organization_settings.settings → settings_value
- material_attachments.key → storage_key
- users.extra              → extra_data
- students.extra           → extra_data

Catatan: `notes` pada payments/ppdb_applications/staff_attendance dipertahankan
— nama itu sudah deskriptif untuk konteks tabelnya.
"""

from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0029_column_renames"
down_revision: str | None = "0028_drop_prefix_indexes"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


RENAMES: tuple[tuple[str, str, str], ...] = (
    # (table, old_column, new_column)
    ("config_registry", "key", "config_key"),
    ("config_registry", "group", "config_group"),
    ("config_overrides", "key", "config_key"),
    ("config_overrides", "value", "config_value"),
    ("exam_events", "metadata", "event_details"),
    ("staff_tasks", "metadata", "task_details"),
    ("organization_settings", "settings", "settings_value"),
    ("material_attachments", "key", "storage_key"),
    ("users", "extra", "extra_data"),
    ("students", "extra", "extra_data"),
)


def upgrade() -> None:
    for table, old, new in RENAMES:
        op.execute(f'ALTER TABLE {table} RENAME COLUMN "{old}" TO {new}')


def downgrade() -> None:
    for table, old, new in reversed(RENAMES):
        op.execute(f"ALTER TABLE {table} RENAME COLUMN {new} TO \"{old}\"")
