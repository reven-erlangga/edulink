-- Session lifecycle: distinguish legacy tracked sessions from Hydra SSO
-- sessions and map Hydra login session IDs so single-session revoke can call
-- Hydra admin DELETE ?sid=<hydra_session_id>.
ALTER TABLE auth_sessions ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'legacy';
ALTER TABLE auth_sessions ADD COLUMN IF NOT EXISTS hydra_session_id TEXT;

ALTER TABLE auth_sessions DROP CONSTRAINT IF EXISTS auth_sessions_source_check;
ALTER TABLE auth_sessions ADD CONSTRAINT auth_sessions_source_check
    CHECK (source IN ('legacy', 'hydra'));

CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sessions_hydra_session
    ON auth_sessions (hydra_session_id)
    WHERE hydra_session_id IS NOT NULL AND hydra_session_id <> '';
