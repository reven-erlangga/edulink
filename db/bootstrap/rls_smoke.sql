-- Smoke test RLS (manual / sessi debugging) — plans/03 §3.4, plans/08 §8.9
-- Jalankan manual dengan docker exec -i (bukan untuk CI) untuk cek live:
--   docker exec -i edulink-backend-postgres psql -U edulink -d edulink_tenant < db/bootstrap/rls_smoke.sql
SET ROLE edulink_api;

-- 0 baris — tanpa snapshot scope, hanya RLS lock murni
SELECT count(*) AS org_rows_no_ctx FROM organizations;
SELECT count(*) AS user_rows_no_ctx FROM users;
SELECT count(*) AS school_rows_no_ctx FROM schools;
