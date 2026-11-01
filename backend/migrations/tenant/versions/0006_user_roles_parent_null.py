"""user_roles CHECK — parent org-level & school_id NULL diperbolehkan.

Revision ID: 0006_user_roles_parent_null
Revises: 0005_data_master
Create Date: 2026-11-02
"""
from __future__ import annotations

from alembic import op

revision = "0006_user_roles_parent_null"
down_revision = "0005_data_master"
branch_labels = None
depends_on = None

ORG_ROLES = ("owner", "admin", "treasurer", "parent")  # parent: school_id NULL, org-wide
SCHOOL_ROLES = (
    "admin", "it", "librarian", "principal", "staff",
    "student", "teacher", "finance",
)


def upgrade() -> None:
    op.execute("ALTER TABLE user_roles DROP CONSTRAINT IF EXISTS ck_user_roles_role_level_school_id")
    org_sql = ", ".join(f"'{r}'" for r in ORG_ROLES)
    school_sql = ", ".join(f"'{r}'" for r in SCHOOL_ROLES)
    op.execute(
        f"ALTER TABLE user_roles ADD CONSTRAINT ck_user_roles_role_level_school_id CHECK ("
        f"(school_id IS NULL AND role IN ({org_sql})) OR "
        f"(school_id IS NOT NULL AND role IN ({school_sql})))"
    )


def downgrade() -> None:
    op.execute("ALTER TABLE user_roles DROP CONSTRAINT IF EXISTS ck_user_roles_role_level_school_id")
    op.execute(
        "ALTER TABLE user_roles ADD CONSTRAINT ck_user_roles_role_level_school_id CHECK ("
        "(school_id IS NULL AND role IN ('owner', 'admin', 'treasurer')) OR "
        "(school_id IS NOT NULL AND role IN ('admin', 'it', 'librarian', 'parent', 'principal', "
        "'staff', 'student', 'teacher', 'finance')))"
    )
