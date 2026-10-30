"""tenant core — organizations, schools, education_levels, users, user_roles + RLS

Revision ID: 0001_tenant_core
Revises:
Create Date: 2026-10-30
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import JSONB

revision = "0001_tenant_core"
down_revision = None
branch_labels = None
depends_on = None

ORG_ROLES = ("owner", "admin", "treasurer")
SCHOOL_ROLES = ("admin", "it", "librarian", "parent", "principal", "staff", "student", "teacher", "finance")


def upgrade() -> None:
    op.create_table(
        "organizations",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("name", sa.String(255), nullable=False),
        sa.Column("slug", sa.String(120), nullable=False, unique=True),
        sa.Column("branding", JSONB, server_default="{}"),
        sa.Column("is_active", sa.Boolean, nullable=False, server_default="true"),
        sa.Column("subdomain", sa.String(120), unique=True),
        sa.Column("custom_domain", sa.String(255)),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
    )

    op.create_table(
        "education_levels",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("code", sa.String(10), nullable=False),
        sa.Column("name", sa.String(120), nullable=False),
        sa.Column("sort_order", sa.Integer, server_default="0"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "code", name="uq_org_edu_level_code"),
    )

    op.create_table(
        "schools",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("name", sa.String(255), nullable=False),
        sa.Column("code", sa.String(20), nullable=False),
        sa.Column("timezone", sa.String(64), server_default="Asia/Jakarta", nullable=False),
        sa.Column("address", sa.Text),
        sa.Column("onboarding_state", sa.String(30), nullable=False, server_default="new"),
        sa.Column("is_active", sa.Boolean, nullable=False, server_default="true"),
        sa.Column("education_level_ids", JSONB, server_default="[]"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "code", name="uq_org_school_code"),
    )
    op.create_index("ix_schools_organization_id", "schools", ["organization_id"])

    op.create_table(
        "users",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("email", sa.String(255), nullable=False),
        sa.Column("password_hash", sa.String(255)),
        sa.Column("full_name", sa.String(255), nullable=False),
        sa.Column("phone", sa.String(30)),
        sa.Column("photo_url", sa.String(500)),
        sa.Column("is_active", sa.Boolean, nullable=False, server_default="true"),
        sa.Column("last_login_at", sa.DateTime(timezone=True)),
        sa.Column("extra", JSONB, server_default="{}"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "email", name="uq_org_user_email"),
    )
    op.create_index("ix_users_organization_id", "users", ["organization_id"])

    org_roles_sql = ", ".join(f"'{r}'" for r in ORG_ROLES)
    school_roles_sql = ", ".join(f"'{r}'" for r in SCHOOL_ROLES)
    op.create_table(
        "user_roles",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("user_id", sa.Uuid(), sa.ForeignKey("users.id"), nullable=False),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id")),
        sa.Column("role", sa.String(30), nullable=False),
        sa.Column("is_primary", sa.Boolean, server_default="false", nullable=False),
        sa.Column("is_active", sa.Boolean, server_default="true", nullable=False),
        sa.Column("granted_by", sa.Uuid, sa.ForeignKey("users.id")),
        sa.Column("granted_at", sa.DateTime(timezone=True), server_default="now()"),
        sa.Column("revoked_by", sa.Uuid, sa.ForeignKey("users.id")),
        sa.Column("revoked_at", sa.DateTime(timezone=True)),
        sa.CheckConstraint(  # plans/08 §8.3 — level ditentukan school_id NULL/NOT NULL
            f"(school_id IS NULL AND role IN ({org_roles_sql})) OR "
            f"(school_id IS NOT NULL AND role IN ({school_roles_sql}))",
            name="role_level_school_id",
        ),
    )
    op.create_index(
        "uq_user_roles_org_unique", "user_roles",
        ["user_id", "organization_id", "role"],
        unique=True, postgresql_where=sa.text("school_id IS NULL"),
    )
    op.create_index(
        "uq_user_roles_school_unique", "user_roles",
        ["user_id", "school_id"],
        unique=True, postgresql_where=sa.text("school_id IS NOT NULL"),
    )
    op.create_index("ix_user_roles_organization_id", "user_roles", ["organization_id"])
    op.create_index("ix_user_roles_user_id", "user_roles", ["user_id"])
    op.create_index("ix_user_roles_school_id", "user_roles", ["school_id"])

    # --- RLS bootstrap (plans/03 §3.4) — langsung di migrasi agar dev/prod seragam
    for table in ("organizations", "education_levels", "schools", "users", "user_roles"):
        op.execute(f"ALTER TABLE {table} ENABLE ROW LEVEL SECURITY")
        op.execute(f"ALTER TABLE {table} FORCE ROW LEVEL SECURITY")

    op.execute("""
CREATE POLICY org_isolation ON organizations
  FOR ALL TO edulink_api
  USING (id = current_setting('app.current_organization', true)::uuid)
""")

    op.execute("""
CREATE POLICY school_org_education_isolation ON education_levels
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid)
""")

    op.execute("""
CREATE POLICY school_org_isolation ON schools
  FOR ALL TO edulink_api
  USING (
    organization_id = current_setting('app.current_organization', true)::uuid
    AND id = ANY (string_to_array(current_setting('app.accessible_schools', true), ',')::uuid[])
  )
""")

    op.execute("""
CREATE POLICY user_org_isolation ON users
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid)
""")

    op.execute("""
CREATE POLICY user_roles_org_isolation ON user_roles
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid)
""")


def downgrade() -> None:
    op.drop_table("user_roles")
    op.drop_table("users")
    op.drop_table("schools")
    op.drop_table("education_levels")
    op.drop_table("organizations")
