-- Unify all configuration into the single `settings` table.
--
-- `settings` now stores:
--   scope = 'platform'      generic platform settings (existing /api/v1/settings)
--   scope = 'registry'      config registry definitions + defaults (former cfg_reg)
--   scope = 'organization'  org-level overrides (former cfg_ovr scope=organization)
--   scope = 'school'        school-level overrides (former cfg_ovr scope=school)
--
-- `type` becomes TEXT so registry types (`enum`, `jsonb`, ...) are supported.

ALTER TABLE settings ALTER COLUMN type TYPE TEXT USING type::text;
DROP TYPE IF EXISTS setting_type;

ALTER TABLE settings ADD COLUMN IF NOT EXISTS scope TEXT NOT NULL DEFAULT 'platform';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS org_id UUID;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS school_id UUID;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS config_group TEXT NOT NULL DEFAULT 'Umum';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS sort_order INTEGER NOT NULL DEFAULT 0;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS is_sensitive BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS scopes TEXT[] NOT NULL DEFAULT ARRAY['platform']::text[];
ALTER TABLE settings ADD COLUMN IF NOT EXISTS allowed_values TEXT[];
ALTER TABLE settings ADD COLUMN IF NOT EXISTS min_value DOUBLE PRECISION;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS max_value DOUBLE PRECISION;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS options JSONB;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS set_by UUID;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS set_at TIMESTAMPTZ;

ALTER TABLE settings DROP CONSTRAINT IF EXISTS settings_key_key;
ALTER TABLE settings DROP CONSTRAINT IF EXISTS ck_settings_scope;
ALTER TABLE settings ADD CONSTRAINT ck_settings_scope
    CHECK (scope IN ('platform', 'registry', 'organization', 'school'));

DROP INDEX IF EXISTS uq_settings_platform_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_settings_platform_key
    ON settings (key) WHERE scope = 'platform';
CREATE UNIQUE INDEX IF NOT EXISTS uq_settings_registry_key
    ON settings (key) WHERE scope = 'registry';
CREATE UNIQUE INDEX IF NOT EXISTS uq_settings_org_key
    ON settings (key, org_id) WHERE scope = 'organization';
CREATE UNIQUE INDEX IF NOT EXISTS uq_settings_school_key
    ON settings (key, school_id) WHERE scope = 'school';

CREATE INDEX IF NOT EXISTS ix_settings_registry_group
    ON settings (scope, config_group, sort_order) WHERE scope = 'registry';

DO $$
BEGIN
    IF to_regclass('public.cfg_reg') IS NOT NULL THEN
        INSERT INTO settings (
            id, key, module, name, description, value, type, scope,
            config_group, sort_order, is_sensitive, scopes, allowed_values,
            min_value, max_value, options, created_at, updated_at
        )
        SELECT
            gen_random_uuid(), r.config_key, 'config', r.label,
            jsonb_build_object('id', COALESCE(r.description, '')),
            r.default_value, r.value_type, 'registry',
            r.config_group, r.sort_order, r.is_sensitive, r.scope, r.allowed_values,
            r.min_value, r.max_value, r.options, now(), COALESCE(r.updated_at, now())
        FROM cfg_reg r
        ON CONFLICT DO NOTHING;
    END IF;

    IF to_regclass('public.cfg_ovr') IS NOT NULL THEN
        INSERT INTO settings (
            id, key, module, name, description, value, type, scope,
            org_id, school_id, set_by, set_at, created_at, updated_at
        )
        SELECT
            o.id, o.config_key, 'config',
            COALESCE((SELECT s.name FROM settings s WHERE s.scope = 'registry' AND s.key = o.config_key), o.config_key),
            '{}'::jsonb, o.value,
            COALESCE((SELECT s.type FROM settings s WHERE s.scope = 'registry' AND s.key = o.config_key), 'string'),
            CASE WHEN o.scope = 'school' THEN 'school' ELSE 'organization' END,
            o.org_id, o.school_id, o.set_by, o.set_at,
            COALESCE(o.set_at, now()), COALESCE(o.set_at, now())
        FROM cfg_ovr o
        ON CONFLICT DO NOTHING;
    END IF;

    IF to_regclass('public.cfg_ovr') IS NOT NULL THEN
        DROP TABLE cfg_ovr;
    END IF;
    IF to_regclass('public.cfg_reg') IS NOT NULL THEN
        DROP TABLE cfg_reg;
    END IF;
END $$;
