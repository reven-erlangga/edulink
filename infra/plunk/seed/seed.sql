-- Deterministic local Plunk seed. Safe to re-run (upsert by fixed ID).
-- IDs are shared with apps/auth config defaults and tests.
\getenv api_key PLUNK_API_KEY
\getenv template_body PLUNK_RESET_TEMPLATE_BODY
\getenv notification_template_body PLUNK_NOTIFICATION_TEMPLATE_BODY
\getenv admin_password PLUNK_ADMIN_PASSWORD

CREATE EXTENSION IF NOT EXISTS pgcrypto;

BEGIN;

INSERT INTO projects (id, name, public, disabled, tracking, language, "createdAt", "updatedAt")
VALUES (
    '22222222-2222-4222-8222-222222222222',
    'EduLink',
    'pk_' || encode(digest('edulink-plunk-local-project', 'sha256'), 'hex'),
    false,
    'DISABLED'::"TrackingMode",
    'id',
    now(),
    now()
)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    public = EXCLUDED.public,
    disabled = false,
    tracking = EXCLUDED.tracking,
    language = EXCLUDED.language,
    "updatedAt" = now();

INSERT INTO users (id, email, password, type, "emailVerified", "createdAt", "updatedAt")
VALUES (
    '33333333-3333-4333-8333-333333333333',
    'admin@edulink.local',
    crypt(:'admin_password', gen_salt('bf', 10)),
    'PASSWORD'::"AuthMethod",
    true,
    now(),
    now()
)
ON CONFLICT (id) DO UPDATE SET
    email = EXCLUDED.email,
    password = EXCLUDED.password,
    type = EXCLUDED.type,
    "emailVerified" = true,
    "updatedAt" = now();

INSERT INTO memberships ("userId", "projectId", role, "createdAt", "updatedAt")
VALUES (
    '33333333-3333-4333-8333-333333333333',
    '22222222-2222-4222-8222-222222222222',
    'OWNER'::"Role",
    now(),
    now()
)
ON CONFLICT ("userId", "projectId") DO UPDATE SET
    role = EXCLUDED.role,
    "updatedAt" = now();

INSERT INTO domains (id, domain, verified, "dkimTokens", "projectId", "createdAt", "updatedAt")
VALUES (
    '44444444-4444-4444-8444-444444444444',
    'edulink.local',
    true,
    '["plunk-local-dkim-1","plunk-local-dkim-2","plunk-local-dkim-3"]'::jsonb,
    '22222222-2222-4222-8222-222222222222',
    now(),
    now()
)
ON CONFLICT (id) DO UPDATE SET
    domain = EXCLUDED.domain,
    verified = true,
    "dkimTokens" = EXCLUDED."dkimTokens",
    "projectId" = EXCLUDED."projectId",
    "updatedAt" = now();

INSERT INTO templates (
    id, name, description, subject, body, "from", "fromName", "replyTo", type, "projectId", "createdAt", "updatedAt"
)
VALUES (
    '11111111-1111-4111-8111-111111111111',
    'EduLink Reset Password',
    'Template email lupa kata sandi akun EduLink (tenant-aware, sekali pakai)',
    'Atur Ulang Kata Sandi EduLink',
    :'template_body',
    'noreply@edulink.local',
    'EduLink',
    NULL,
    'TRANSACTIONAL'::"TemplateType",
    '22222222-2222-4222-8222-222222222222',
    now(),
    now()
)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    subject = EXCLUDED.subject,
    body = EXCLUDED.body,
    "from" = EXCLUDED."from",
    "fromName" = EXCLUDED."fromName",
    "replyTo" = EXCLUDED."replyTo",
    type = EXCLUDED.type,
    "projectId" = EXCLUDED."projectId",
    "updatedAt" = now();

INSERT INTO templates (
    id, name, description, subject, body, "from", "fromName", "replyTo", type, "projectId", "createdAt", "updatedAt"
)
VALUES (
    '33333333-3333-4333-8333-333333333333',
    'EduLink Security Notification',
    'Template notifikasi keamanan akun EduLink (login baru, ganti kata sandi, verifikasi email, MFA)',
    'Notifikasi Keamanan EduLink',
    :'notification_template_body',
    'noreply@edulink.local',
    'EduLink',
    NULL,
    'TRANSACTIONAL'::"TemplateType",
    '22222222-2222-4222-8222-222222222222',
    now(),
    now()
)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    subject = EXCLUDED.subject,
    body = EXCLUDED.body,
    "from" = EXCLUDED."from",
    "fromName" = EXCLUDED."fromName",
    "replyTo" = EXCLUDED."replyTo",
    type = EXCLUDED.type,
    "projectId" = EXCLUDED."projectId",
    "updatedAt" = now();

INSERT INTO api_keys (
    id, "projectId", name, hash, "lastFour", format, "fullAccess", permissions, "domainRestricted", "createdAt", "updatedAt"
)
VALUES (
    '55555555-5555-4555-8555-555555555555',
    '22222222-2222-4222-8222-222222222222',
    'EduLink Auth Service',
    encode(digest(convert_to(:'api_key', 'UTF8'), 'sha256'), 'hex'),
    right(:'api_key', 4),
    'V1'::"ApiKeyFormat",
    true,
    '{}'::jsonb,
    false,
    now(),
    now()
)
ON CONFLICT (id) DO UPDATE SET
    "projectId" = EXCLUDED."projectId",
    name = EXCLUDED.name,
    hash = EXCLUDED.hash,
    "lastFour" = EXCLUDED."lastFour",
    format = EXCLUDED.format,
    "fullAccess" = true,
    permissions = '{}'::jsonb,
    "domainRestricted" = false,
    "revokedAt" = NULL,
    "updatedAt" = now();

COMMIT;
