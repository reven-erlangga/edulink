-- Auth service own identity database (database-per-service).
CREATE TABLE IF NOT EXISTS auth_users (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    tenant TEXT NOT NULL,
    email TEXT NOT NULL,
    full_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    roles TEXT[] NOT NULL DEFAULT '{}',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT auth_users_tenant_email_key UNIQUE (tenant, email)
);

CREATE INDEX IF NOT EXISTS idx_auth_users_tenant_email_lower
    ON auth_users (lower(tenant), lower(email));
