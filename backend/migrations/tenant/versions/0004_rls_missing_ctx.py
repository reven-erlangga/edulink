"""RLS helpers: current_setting ''/missing → NULL (deny-by-default), bukan error

Revision ID: 0004_rls_missing_ctx
Revises: 0003_auth
Create Date: 2026-10-31

Fix `08` §3.4: sebelumnya `current_setting(...)::uuid` THROW 'invalid input syntax'
ketika GUC unset/kosong (pool spun fresh conn). Sekarang policy pakai helper
`app_setting_uuid()` / `app_accessible_schools()` yang defensive:
  - missing / '' → NULL / {} → policy false (0 row) — deny-by-default
"""
from __future__ import annotations

from alembic import op

revision = "0004_rls_missing_ctx"
down_revision = "0003_auth"
branch_labels = None
depends_on = None

HELPER_SQL = """
CREATE OR REPLACE FUNCTION app_setting_uuid(key text)
RETURNS uuid LANGUAGE plpgsql STABLE AS $$
DECLARE v text;
BEGIN
  v := current_setting(key, true);
  IF v IS NULL OR v = '' THEN
    RETURN NULL;
  END IF;
  BEGIN
    RETURN v::uuid;
  EXCEPTION WHEN invalid_text_representation THEN
    RETURN NULL;
  END;
END $$;

CREATE OR REPLACE FUNCTION app_accessible_schools()
RETURNS uuid[] LANGUAGE plpgsql STABLE AS $$
DECLARE v text;
BEGIN
  v := current_setting('app.accessible_schools', true);
  IF v IS NULL OR btrim(v) = '' THEN
    RETURN '{}'::uuid[];
  END IF;
  BEGIN
    RETURN string_to_array(v, ',')::uuid[];
  EXCEPTION WHEN invalid_text_representation THEN
    RETURN '{}'::uuid[];
  END;
END $$;
"""

RESET_POLICIES = [
    # (table, policy_name, using_sql)
    ("organizations", "org_isolation",
     "id = app_setting_uuid('app.current_organization')"),
    ("education_levels", "school_org_education_isolation",
     "organization_id = app_setting_uuid('app.current_organization')"),
    ("schools", "school_org_isolation",
     "organization_id = app_setting_uuid('app.current_organization') "
     "AND id = ANY (app_accessible_schools())"),
    ("users", "user_org_isolation",
     "organization_id = app_setting_uuid('app.current_organization')"),
    ("user_roles", "user_roles_org_isolation",
     "organization_id = app_setting_uuid('app.current_organization')"),
    ("user_sessions", "user_sessions_org_isolation",
     "user_id IN (SELECT id FROM users WHERE organization_id = app_setting_uuid('app.current_organization'))"),
    ("audit_logs", "audit_org_isolation",
     "organization_id = app_setting_uuid('app.current_organization')"),
    ("organization_settings", "org_isolation",
     "organization_id = app_setting_uuid('app.current_organization')"),
    ("config_overrides", "org_isolation",
     "(scope = 'organization' AND organization_id = app_setting_uuid('app.current_organization')) "
     "OR (scope = 'school' AND school_id = ANY (app_accessible_schools()))"),
]


def upgrade() -> None:
    op.execute(HELPER_SQL)
    for table, policy, using in RESET_POLICIES:
        op.execute(f"DROP POLICY IF EXISTS {policy} ON {table}")
        op.execute(
            f"CREATE POLICY {policy} ON {table} FOR ALL TO edulink_api USING ({using})"
        )


def downgrade() -> None:
    pass  # helper + policies aman; downgrade no-op
