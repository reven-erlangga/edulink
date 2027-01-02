-- Access service RBAC schema (PostgreSQL).
-- Owned exclusively by the access service.

CREATE TABLE IF NOT EXISTS roles (
    code TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    permissions TEXT[] NOT NULL DEFAULT '{}'
);

CREATE TABLE IF NOT EXISTS user_roles (
    foundation_id UUID NOT NULL,
    user_id UUID NOT NULL,
    role TEXT NOT NULL REFERENCES roles (code) ON UPDATE CASCADE ON DELETE CASCADE,
    assigned_by UUID NOT NULL,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (foundation_id, user_id, role)
);

CREATE INDEX IF NOT EXISTS idx_user_roles_foundation_role
    ON user_roles (foundation_id, role);

CREATE INDEX IF NOT EXISTS idx_user_roles_user
    ON user_roles (user_id);
