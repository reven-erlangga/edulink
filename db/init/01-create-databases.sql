-- EduLink — create the 2 physical databases in 1 cluster (plans/03 §3.3.1)
-- Idempotent. Modes:
--   1) auto: docker-entrypoint saat volume pertama (di Docker Desktop / Linux)
--   2) fallback: `make db-init` — docker exec -i ... psql < db/init/*.sql
-- (Sekunder-nya: ./db/init bind-mount mungkin tidak tersedia di runtime VM
--  Colima jika project di luar /Users — make db-init tetap bekerja.)
SELECT 'CREATE DATABASE edulink_tenant' WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'edulink_tenant')\gexec
SELECT 'CREATE DATABASE edulink_platform' WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'edulink_platform')\gexec

-- Nama database: lowercase snake, prefix edulink_, TANPA suffix environment.
-- dev/staging/prod pakai nama sama; beda host/cluster + credentials (plans/03 §3.3.1).
-- Silo enterprise (P2): edulink_org_<slug> via organizations.db_cluster (plans/21 §21.8).
