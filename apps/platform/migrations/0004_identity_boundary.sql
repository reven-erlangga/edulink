-- Identity boundary: apps/auth owns credentials, sessions, invitations, and
-- roles; the platform service owns profile/school relations only. Remove the
-- duplicated credential and role columns from platform users.
ALTER TABLE users DROP COLUMN IF EXISTS password_hash;
ALTER TABLE users DROP COLUMN IF EXISTS roles;
