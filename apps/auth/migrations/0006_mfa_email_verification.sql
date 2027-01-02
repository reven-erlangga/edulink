-- MFA (TOTP two-step login), email verification OTP, and verified-email marker.
-- TOTP secrets are stored base32-encoded; protect this database at rest
-- (disk/volume encryption) like other credential material.

ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS auth_user_mfa (
    user_id     UUID PRIMARY KEY REFERENCES auth_users(id) ON DELETE CASCADE,
    secret      TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active')),
    enrolled_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_mfa_login_challenges (
    id          UUID PRIMARY KEY,
    token_hash  TEXT NOT NULL UNIQUE,
    user_id     UUID NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    role        TEXT NOT NULL,
    purpose     TEXT NOT NULL CHECK (purpose IN ('verify', 'enroll')),
    tenant      TEXT NOT NULL,
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    device      TEXT NOT NULL DEFAULT '',
    attempts    INT NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_mfa_challenges_user
    ON auth_mfa_login_challenges (user_id, expires_at);

CREATE TABLE IF NOT EXISTS auth_email_verification_tokens (
    user_id     UUID NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    code_hash   TEXT NOT NULL,
    attempts    INT NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id)
);
