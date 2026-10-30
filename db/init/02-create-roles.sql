-- EduLink — DB roles (plans/03 §3.3.1). Idempotent; dijalankan per database oleh
-- `make db-init` (role = cluster-global, GRANT = per database).
--
-- edulink_tenant → app runtime role:  edulink_api (RLS), edulink_api_bypass (migrasi/platform staff)
-- edulink_platform → portal role:     edulink_portal
-- App runtime TIDAK PERNAH connect sebagai superuser `edulink`.
--
-- Password di sini dev-only; production pakai secret manager.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'edulink_api') THEN
    CREATE ROLE edulink_api LOGIN PASSWORD 'edulink-api';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'edulink_api_bypass') THEN
    CREATE ROLE edulink_api_bypass LOGIN PASSWORD 'edulink-bypass';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'edulink_portal') THEN
    CREATE ROLE edulink_portal LOGIN PASSWORD 'edulink-portal';
  END IF;
END $$;

GRANT USAGE ON SCHEMA public TO edulink_api, edulink_api_bypass, edulink_portal;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO edulink_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT ALL ON TABLES TO edulink_api_bypass, edulink_portal;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT USAGE, SELECT, UPDATE ON SEQUENCES TO edulink_api, edulink_api_bypass, edulink_portal;
