"""config engine + organization settings (tenant)

Revision ID: 0002_config_engine
Revises: 0001_tenant_core
Create Date: 2026-10-30

Sumber skema: plans/04 §4.2 (config_registry/config_overrides) + §4.14.3
(organization_settings, `07` §7.10).
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import ARRAY, JSONB

revision = "0002_config_engine"
down_revision = "0001_tenant_core"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "config_registry",
        sa.Column("key", sa.String(120), primary_key=True),
        sa.Column("value_type", sa.String(10), nullable=False),
        sa.Column("default_value", JSONB, nullable=False),
        sa.Column("label", sa.String(255), nullable=False),
        sa.Column("description", sa.Text),
        sa.Column("scope", ARRAY(sa.String), nullable=False, server_default=sa.text("ARRAY['organization']::varchar[]")),
        sa.Column("overridable_by_plan", sa.Boolean, nullable=False, server_default="true"),
        sa.Column("min_value", sa.Integer),
        sa.Column("max_value", sa.Integer),
        sa.Column("allowed_values", ARRAY(sa.String)),
        sa.Column("options", JSONB),
        sa.Column("group", sa.String(60), nullable=False, server_default="Umum"),
        sa.Column("sort_order", sa.Integer, server_default="0", nullable=False),
        sa.Column("depends_on", JSONB),
        sa.Column("is_sensitive", sa.Boolean, nullable=False, server_default="false"),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )

    op.create_table(
        "config_overrides",
        sa.Column("id", sa.BigInteger, primary_key=True, autoincrement=True),
        sa.Column("key", sa.String(120), sa.ForeignKey("config_registry.key"), nullable=False),
        sa.Column("scope", sa.String(20), nullable=False),
        sa.Column("plan_id", sa.Uuid),
        sa.Column("organization_id", sa.Uuid),
        sa.Column("school_id", sa.Uuid),
        sa.Column("class_id", sa.Uuid),
        sa.Column("subject_id", sa.Uuid),
        sa.Column("class_subject_id", sa.Uuid),
        sa.Column("user_id", sa.Uuid),
        sa.Column("value", JSONB, nullable=False),
        sa.Column("effective_from", sa.DateTime(timezone=True)),
        sa.Column("set_by", sa.Uuid),
        sa.Column("set_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.UniqueConstraint(
            "key", "plan_id", "organization_id", "school_id",
            "class_id", "subject_id", "class_subject_id", "user_id",
            name="uq_config_overrides_scope",
        ),
    )
    op.create_index(
        "ix_cfg_ov_org_key", "config_overrides",
        ["organization_id", "key"],
        postgresql_where=sa.text("scope = 'organization'"),
    )
    op.create_index(
        "ix_cfg_ov_school_key", "config_overrides",
        ["school_id", "key"],
        postgresql_where=sa.text("scope = 'school'"),
    )
    op.create_index(
        "ix_cfg_ov_cs_key", "config_overrides",
        ["class_subject_id", "key"],
        postgresql_where=sa.text("scope = 'subject'"),
    )

    op.create_table(
        "organization_settings",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False, unique=True),
        sa.Column("timezone", sa.String(64), nullable=False, server_default="Asia/Jakarta"),
        sa.Column("locale", sa.String(10), nullable=False, server_default="id-ID"),
        sa.Column("currency", sa.String(10), nullable=False, server_default="IDR"),
        sa.Column("settings", JSONB, server_default="{}"),
        sa.Column("integrations", JSONB, server_default="{}"),
        sa.Column("schedule_settings", JSONB, server_default="{}"),
        sa.Column("billing_settings", JSONB, server_default="{}"),
        sa.Column("updated_by", sa.Uuid),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
    )

    # RLS untuk organization_settings
    op.execute("ALTER TABLE organization_settings ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE organization_settings FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY org_isolation ON organization_settings
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid)
""")
    op.execute("ALTER TABLE config_overrides ENABLE ROW LEVEL SECURITY")
    op.execute("ALTER TABLE config_overrides FORCE ROW LEVEL SECURITY")
    op.execute("""
CREATE POLICY org_isolation ON config_overrides
  FOR ALL TO edulink_api
  USING (
    (scope = 'organization' AND organization_id = current_setting('app.current_organization', true)::uuid)
    OR (scope = 'school' AND school_id = ANY (string_to_array(current_setting('app.accessible_schools', true), ',')::uuid[]))
  )
""")
    # config_registry = global default, dibaca oleh tenant tanpa RLS (read-only)


def downgrade() -> None:
    op.drop_table("organization_settings")
    op.drop_table("config_overrides")
    op.drop_table("config_registry")
