# EduLink — RLS bootstrap, database edulink_tenant (plans/03 §3.4, plans/08 §8.4).
# Jalankan SETELAH migrasi: make bootstrap-rls  (atau simpan sebagai op di Alembic data-migration)
-- require organization context untuk app runtime
ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations FORCE ROW LEVEL SECURITY;
CREATE POLICY org_isolation ON organizations
  FOR ALL TO edulink_api
  USING (id = current_setting('app.current_organization', true)::uuid);

ALTER TABLE schools ENABLE ROW LEVEL SECURITY;
ALTER TABLE schools FORCE ROW LEVEL SECURITY;
-- id = ANY(snapshot): org-level user dapat semua sekolah; school-level user
-- hanya sekolah di snapshot `accessible_schools` (plans/08 §8.4)
CREATE POLICY school_org_isolation ON schools
  FOR ALL TO edulink_api
  USING (
    organization_id = current_setting('app.current_organization', true)::uuid
    AND id = ANY (string_to_array(current_setting('app.accessible_schools', true), ',')::uuid[])
  );

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
CREATE POLICY user_org_isolation ON users
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid);

ALTER TABLE user_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE user_roles FORCE ROW LEVEL SECURITY;
CREATE POLICY user_roles_org_isolation ON user_roles
  FOR ALL TO edulink_api
  USING (organization_id = current_setting('app.current_organization', true)::uuid);

-- Helper tidak lagi dipakai (policy schools langsung pakai array snapshot).

-- Catatan: platform staff (edulink_api_bypass) TIDAK terikat policy ini —
-- by design (plans/08 §8.4). Semua aksinya tercatat di platform_audit_logs.
