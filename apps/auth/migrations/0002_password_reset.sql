-- Password reset tokens for self-service forgot-password flow.
-- Only SHA-256 hashes of raw tokens are stored; raw tokens are sent by email once.
CREATE TABLE IF NOT EXISTS auth_password_reset_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_auth_password_reset_tokens_user_created
    ON auth_password_reset_tokens (user_id, created_at DESC);
