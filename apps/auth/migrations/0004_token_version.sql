-- Token versioning: bumping token_version invalidates all previously issued
-- access/refresh tokens for the user (used on role/scope changes and resets).
ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS token_version BIGINT NOT NULL DEFAULT 0;
