-- Identity core: complete user claims, sessions, invitations, activation codes,
-- lockout state, and audit logging. Idempotent for existing auth databases.

ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS phone TEXT;
ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS photo_url TEXT;
ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS schools TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS classes TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS failed_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS locked_until TIMESTAMPTZ;
ALTER TABLE auth_users ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;

-- Tracked login sessions (Hydra login sessions do not expose device/IP/UA).
CREATE TABLE IF NOT EXISTS auth_sessions (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    organization_id UUID,
    tenant TEXT NOT NULL DEFAULT '',
    device TEXT,
    ip TEXT,
    user_agent TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_auth_sessions_user_active
    ON auth_sessions (user_id, revoked_at, expires_at);

-- Invitations: auth owns token/password/role activation; platform owns profile.
CREATE TABLE IF NOT EXISTS auth_invitations (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    tenant TEXT NOT NULL,
    school_id UUID,
    full_name TEXT NOT NULL,
    email TEXT NOT NULL,
    phone TEXT,
    role TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'used', 'cancelled', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL,
    invited_by UUID,
    created_user_id UUID REFERENCES auth_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_auth_invitations_org_created
    ON auth_invitations (organization_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_auth_invitations_pending_email
    ON auth_invitations (organization_id, lower(email))
    WHERE status = 'pending';

-- Student/guardian activation codes (issued by school_admin or auth admin API).
CREATE TABLE IF NOT EXISTS auth_activation_codes (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    tenant TEXT NOT NULL,
    school_id UUID,
    code TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL CHECK (role IN ('student', 'parent')),
    target_id TEXT,
    full_name TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'unused'
        CHECK (status IN ('unused', 'used', 'cancelled')),
    expires_at TIMESTAMPTZ,
    user_id UUID REFERENCES auth_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    used_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_auth_activation_codes_status
    ON auth_activation_codes (status, expires_at);

-- Audit trail for authentication and identity administration events.
CREATE TABLE IF NOT EXISTS auth_audit_logs (
    id UUID PRIMARY KEY,
    action TEXT NOT NULL,
    actor_user_id UUID,
    target_user_id UUID,
    organization_id UUID,
    tenant TEXT,
    school_id UUID,
    ip TEXT,
    user_agent TEXT,
    before JSONB,
    after JSONB,
    meta JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_auth_audit_logs_created
    ON auth_audit_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_auth_audit_logs_actor
    ON auth_audit_logs (actor_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_auth_audit_logs_action
    ON auth_audit_logs (action, created_at DESC);
