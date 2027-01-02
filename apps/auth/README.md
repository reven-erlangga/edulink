# Auth Service (Identity Core)

Go **Kratos** auth service (feature-driven) that owns EduLink credentials,
sessions, invitations, activation codes, token introspection, and identity
administration through **Ory Hydra** SSO and **Plunk** transactional email.

The service owns its own PostgreSQL database (`edulink_auth`) and never shares
tables with other services. Platform profile/school relations stay in
`apps/platform`; credentials and roles are owned here.

## Hardening, configuration & audit pipeline

- `AUTH_ENV=development|test|production` (default `development`). Production
  validation rejects the in-memory store, non-postgres databases without
  `sslmode=require|verify-ca|verify-full`, HTTP or loopback Hydra/Plunk/reset/invite
  URLs, default or weak Hydra/Internal/Plunk/legacy JWT secrets, and a missing
  `AUTH_AUDIT_LOG_PATH`.
- `AUTH_AUDIT_LOG_PATH` enables the structured JSONL audit sink
  (`data.FileAuditSink`). Every audit event is written to both the database and
  this file with top-level `action` and `ip`; `login.success`, `login.failed`
  (including `rate_limited`, `account_locked`, `bad_credentials`, ...) and
  `logout` always carry the client IP resolved from `X-Forwarded-For`,
  `X-Real-IP`, or `RemoteAddr`.
- Token revocation: `auth_users.token_version` (migration
  `0004_token_version.sql`) is embedded in session claims (`token_version`).
  Role/school/class changes (role sync or admin update), resets, and
  activation/deactivation bump the version and revoke tracked/Hydra sessions;
  introspection rejects tokens whose version is stale. This applies to every
  role (admin, teacher, student, parent, staff, etc.). `ChangePassword` keeps the
  current session (revokes only other sessions) by design.
- Browser/API hardening: every `/api/*` response is sent with
  `Cache-Control: private, no-store, max-age=0`, `Pragma: no-cache`,
  `Expires: 0`, and `Vary: Cookie`. State-changing auth endpoints reject `GET`/`HEAD`
  with `405 METHOD_NOT_ALLOWED`. Requests carrying `Origin`/`Referer` are checked
  against `security.allowed_origins` (`AUTH_ALLOWED_ORIGINS`, comma-separated;
  exact origins and wildcard hosts such as `https://*.edulink.id` are supported,
  missing headers are allowed for server-to-server calls). Production requires
  HTTPS non-loopback allowed origins.
- Compose: run from the root compose; the `auth` service mounts the shared named
  volume `edulink-auth-audit-logs` at `/var/log/edulink`; `infra/fluent-bit`
  tails the JSONL file and ships events to OpenObserve stream `auth_audit`
  (`COMPOSE_PROFILES=sso,observability`). Apply migration
  `0004_token_version.sql` to existing development databases or recreate
  `auth-postgres`.


## Audit catalog, PII masking & metrics

- **Event catalog:** `internal/feature/auth/biz/audit_catalog.go` is the
authoritative list (`login.success`, `login.failed`, `account.lockout`,
`logout`, password reset/change, activation, invitation, session, and user-admin
events). See [`docs/audit-events.md`](docs/audit-events.md).
- **PII masking:** every event passes through `biz.MaskAuditEvent` before it
  reaches PostgreSQL or the JSONL sink. Passwords, tokens, authorization
  headers, and activation/reset codes become `[redacted]`; emails, phones,
  names, NIK/NISN, and similar identifiers are partially masked. Unknown
  payload keys are preserved.
- **Metrics:** `GET /metrics` (internal scrape, Prometheus text) exposes
  `edulink_auth_login_failed_total{reason}`, `edulink_auth_account_lockout_total`,
  and `edulink_auth_rate_limited_total{scope}`. Counter wiring lives in
  `biz.WithMetrics`; labels never contain emails, IPs, or credentials.

## Features

- `POST /api/v1/auth/login` — verify credentials (Argon2id), enforce IP
  throttling + account lockout, resolve role, create a tracked session, run the
  Hydra OAuth2 Authorization Code + PKCE flow server-side, and return
  Hydra-issued tokens.
- `POST /api/v1/auth/refresh` — rotate tokens via Hydra `refresh_token` grant.
- `POST /api/v1/auth/logout` — revoke access/refresh tokens at Hydra, delete
  Hydra login/consent sessions, revoke tracked sessions via the unified service,
  and return the RP-initiated `logout_url` when `id_token_hint` +
  `post_logout_redirect_uri` are supplied (frontend redirects browser to it
  instead of only clearing cookies).
- `POST /api/v1/auth/introspect` — **normalized token verification contract**
  `{active, sub, user_id, org, org_id, organization_id, tenant, email, name,
  role, roles, schools, accessible_schools, classes, sid, exp, scope}` with an
  in-process bounded cache (default 30s TTL, `security.introspection_cache_max_entries`
  default 2048; evicted entries are refreshed on next introspection).
- `GET /api/v1/auth/me` — current profile + roles + permissions + accessible
  schools/classes.
- `POST /api/v1/auth/change-password` — verify old password, store new hash,
  and use the unified session service to revoke all other legacy + Hydra sessions while keeping the current one.
- `GET /api/v1/auth/sessions` — unified session service: lists active legacy (`source=legacy`) and Hydra SSO (`source=hydra`, mapped `hydra_session_id`) sessions with device/IP/UA metadata.
- `POST /api/v1/auth/sessions/{id}/revoke` — revoke one session (kick device);
  Hydra sessions call Hydra admin `DELETE /admin/oauth2/auth/sessions/login?sid=<hydra_session_id>` and invalidate introspection cache immediately.
- `POST /api/v1/auth/sessions/revoke-all` — revoke all sessions (optional
  `keep_current: true`); legacy rows are revoked locally, Hydra sessions by sid
  (or by subject + consent when revoking everything).
- `POST /api/v1/auth/forgot-password` — public reset-link request by
  `identifier` (or `email`). Tenant comes from the body `tenant`/`subdomain`
  (server-to-server BFF) or the server-validated `Host` header. Enforces
  per-IP (`password_reset.ip_max_requests`) and per-account
  (`password_reset.account_max_requests`) limits, returns the same generic
  response for existing/unknown/inactive accounts (anti-enumeration), builds
  the link with the tenant host template (`{tenant}`), and emails it via Plunk
  with TTL from config (`password_reset.token_ttl`).
- `POST /api/v1/auth/reset-password` — validate single-use `T1` token,
  enforce `password_policy` (min/max length + character classes), store the new
  Argon2id hash, consume all outstanding reset tokens, revoke tracked sessions
  and Hydra login/consent sessions/tokens.
- `GET /api/v1/auth/password-policy` — public effective password policy
  (`min_length`, `max_length`, `require_uppercase`, `require_lowercase`,
  `require_digit`, `require_symbol`) consumed by frontend hints/minlength.
- Invitations: `POST/GET /api/v1/auth/invitations`,
  `POST /api/v1/auth/invitations/{id}/resend`,
  `POST /api/v1/auth/invitations/{id}/cancel`,
  `POST /api/v1/auth/invitations/accept`.
- Activation: `POST /api/v1/auth/activation/issue`,
  `POST /api/v1/auth/activation/accept` (alias `/api/v1/auth/activate`).
- Admin user ops (authenticated, permission-checked):
  `GET /api/v1/auth/users`, `PATCH/PUT /api/v1/auth/users/{id}`,
  `POST /api/v1/auth/users/import`,
  `POST /api/v1/auth/users/{id}/request-password-reset`,
  `POST /api/v1/auth/users/{id}/deactivate`,
  `POST /api/v1/auth/users/{id}/reactivate` (aliases under
  `/api/v1/auth/admin/users/...`).
- Internal sync: `POST /api/v1/auth/internal/roles/sync` (protected by
  `X-Internal-Secret` / `internal.secret`) called by `apps/access` after role
  assign/revoke and usable by backfill tooling.
- `GET /healthz` — liveness probe.

## Token verification model

All services use the **normalized introspection** model:

1. `apps/auth` issues Hydra access tokens from the login flow and populates
   Hydra session claims with `tenant`, `org_id`, `org`, `organization_id`,
   `email`, `role`, `roles`, `name`, `user_id`, `schools`,
   `accessible_schools`, `classes`, `sid`.
2. Resource services call `POST /api/v1/auth/introspect` (form `token=` or JSON
   `{"token":"..."}`) and cache the normalized result briefly. `apps/auth`
   itself calls Hydra admin introspection and enforces tracked-session
   revocation, so revoked sessions/roles are rejected immediately.
3. Legacy HS256 (`iss=edulink`) remains **dual-mode during migration** only:
   services still verify HS256 locally; `apps/auth` can optionally verify it
   with `AUTH_LEGACY_JWT_SECRET`. New tokens are always Hydra tokens.

Normalized introspection example:

```json
{
  "active": true,
  "sub": "00000000-0000-0000-0000-000000000109",
  "user_id": "00000000-0000-0000-0000-000000000109",
  "org": "00000000-0000-0000-0000-000000000001",
  "org_id": "00000000-0000-0000-0000-000000000001",
  "organization_id": "00000000-0000-0000-0000-000000000001",
  "tenant": "demo",
  "email": "teacher@demo.sch.id",
  "name": "Demo teacher",
  "role": "teacher",
  "roles": ["teacher"],
  "schools": ["11111111-1111-4111-8111-111111111111"],
  "accessible_schools": ["11111111-1111-4111-8111-111111111111"],
  "classes": ["22222222-2222-4222-8222-222222222222"],
  "sid": "session-uuid",
  "exp": 1790000000,
  "scope": "openid offline_access"
}
```

## Identity / role ownership boundary

- **apps/auth** owns credentials (`password_hash`), sessions, invitations,
  activation codes, audit log, and the role/school/class claim snapshot.
- **apps/platform** owns profile/school relations (`users` profile, staff,
  students, parents). Platform migration `0004_identity_boundary.sql` drops
  `password_hash` and `roles` from platform `users`.
- **apps/access** owns foundation role assignments. After assign/revoke it calls
  `POST /api/v1/auth/internal/roles/sync` (`ACCESS_AUTH_SYNC_URL`) with the
  user's current roles so the next login token reflects the change. Until
  access supports school-scoped rows, synced roles are the foundation union;
  school scope is carried via the `schools` claim (backend backfill derives it
  from `user_roles.school_id`). The sync contract also accepts
  `roles: [{role, school_id}]`, `schools`, and `classes`.

## Security parity

- Login throttling: `security.ip_max_attempts` (default 5) failures per
  IP+identifier within `ip_window_seconds` (default 900) → `429 RATE_LIMITED`.
- Account lockout: `security.login_max_attempts` (default 5) failures →
  `locked_until` for `login_lock_minutes` (default 15) → `423 ACCOUNT_LOCKED`.
- Error codes match backend: `BAD_CREDENTIALS`, `ACCOUNT_DISABLED`,
  `ACCOUNT_LOCKED`, `RATE_LIMITED`, `ROLE_NOT_ALLOWED`, `TOKEN_INVALID`,
  `VALIDATION_FAILED`, `RESET_TOKEN_INVALID`, `PERMISSION_DENIED`, `CONFLICT`,
  `NOT_FOUND`, `INVITATION_INVALID`, `ACTIVATION_INVALID`.
- Session lifecycle: `auth_sessions.source` (`legacy` | `hydra`) and
  `auth_sessions.hydra_session_id` map tracked sessions to Hydra login sessions;
  all list/revoke/revoke-all/change-password/logout paths go through one unified
  session service. Cache entries for revoked sessions/users are purged immediately.
- Audit log (`auth_audit_logs`) records login success/failure reasons, logout,
  password change/reset request/completion, session revoke, invitation
  create/resend/cancel/accept, activation issue/accept, admin user update/
  deactivate/reactivate/import, role sync. Tokens/passwords are never logged.
- Password reset and deactivation revoke all tracked sessions plus Hydra login
  and consent sessions. Change-password revokes all other tracked sessions while
  keeping the current session active.

## Supported Roles

`owner`, `admin`, `principal`, `treasurer`, `finance`, `librarian`, `staff`,
`it`, `teacher`, `student`, `parent`. Org-level roles: `owner`, `admin`,
`treasurer`; school-level roles require `school_id` on invitations.

## Layout

```text
apps/auth/
├── cmd/auth/                    # service entrypoint (Kratos app)
├── cmd/hydra-register/          # register/update this service's Hydra OAuth client
├── cmd/backfill/                # backfill auth_users from backend users + user_roles
├── configs/config.yaml          # default config (env overrides supported)
├── internal/
│   ├── conf/                    # config loader (YAML + env)
│   ├── feature/auth/
│   │   ├── biz/                 # entities, repository contracts, usecases, RBAC matrix
│   │   ├── data/                # Hydra/Plunk clients, memory/Postgres repo, backfill
│   │   └── service/             # Kratos HTTP handlers
│   ├── server/                  # Kratos HTTP server + middleware
│   ├── shared/apperr/           # typed application errors
│   └── shared/password/         # Argon2id PHC hash/verify (argon2-cffi compatible)
├── migrations/
│   ├── 0001_init.sql            # auth users schema
│   ├── 0002_password_reset.sql  # single-use password reset tokens
│   ├── 0003_identity_core.sql   # claims fields, sessions, invitations, activation, audit
│   └── 0004_token_version.sql   # token_version for stale-token revocation
├── scripts/seed_dev_users.sql   # dev-only role fixtures (password demo-password)
├── tests/                       # Test Pyramid layout: unit, feature, e2e
├── Makefile
├── Dockerfile
└── docker-compose.yml           # auth + auth-postgres + shared dopbase/hydra/plunk
```

## Integrations

### Ory Hydra (SSO)

The service acts as an OAuth2 client and Hydra login/consent provider helper:

1. Calls Hydra authorize with PKCE.
2. Accepts the Hydra login challenge with subject + complete session claims
   (`tenant`, `org_id`, `org`, `organization_id`, `email`, `role`, `roles`,
   `name`, `user_id`, `schools`, `accessible_schools`, `classes`, `sid`).
3. Follows Hydra's authorization redirect, accepts consent if required.
4. Exchanges the authorization code at Hydra token endpoint.

Environment variables (defaults in `configs/config.yaml`):

- `AUTH_HYDRA_PUBLIC_URL`, `AUTH_HYDRA_INTERNAL_URL`, `AUTH_HYDRA_ADMIN_URL`
- `AUTH_HYDRA_ISSUER`, `AUTH_HYDRA_CLIENT_ID`, `AUTH_HYDRA_CLIENT_SECRET`
- `AUTH_HYDRA_REDIRECT_URI`, `AUTH_HYDRA_AUDIENCE`, `AUTH_HYDRA_SCOPES`
- `AUTH_HYDRA_TIMEOUT`

Register/update the Hydra client after Hydra is running:

```bash
go run ./cmd/hydra-register
# or inside the container
docker compose --profile sso run --rm auth /app/hydra-register
```

### Password reset email link

`AUTH_PASSWORD_RESET_URL_TEMPLATE` (default
`http://{tenant}.localhost:4321/auth/forgot-password`) is rendered per tenant
using the owner's tenant slug; `{tenant}` is replaced and the raw token is
appended as `?token=<T1>`. TTL (`AUTH_PASSWORD_RESET_TTL`), cooldown, and
per-IP/account limits (`AUTH_PASSWORD_RESET_IP_MAX`,
`AUTH_PASSWORD_RESET_ACCOUNT_MAX`, `AUTH_PASSWORD_RESET_RATE_WINDOW`) come from
config. `password_policy` governs new passwords (`AUTH_PASSWORD_MIN_LENGTH`,
`AUTH_PASSWORD_MAX_LENGTH`, `AUTH_PASSWORD_REQUIRE_UPPER|LOWER|DIGIT|SYMBOL`).

### Role sync & backfill

`apps/access` pushes role changes to `POST /api/v1/auth/internal/roles/sync`
when `ACCESS_AUTH_SYNC_URL` and `ACCESS_AUTH_SYNC_SECRET` are configured.

Before switching login traffic from the backend to this service, backfill
identity rows from the tenant database (users + active user_roles + derived
schools/classes):

```bash
# Dry run first
AUTH_BACKFILL_DRY_RUN=true \
AUTH_DATABASE_URL=postgres://auth:auth@127.0.0.1:5437/edulink_auth?sslmode=disable \
BACKEND_TENANT_DATABASE_URL=postgresql://postgres:postgres@127.0.0.1:5432/edulink_tenant \
go run ./cmd/backfill

# Apply (idempotent on tenant+email)
AUTH_DATABASE_URL=... BACKEND_TENANT_DATABASE_URL=... go run ./cmd/backfill
```

The tool maps `organizations.subdomain|slug → tenant`, active `user_roles.role
→ roles`, org-level roles → all active org schools, school-level roles → their
school IDs, and teacher/student/parent class relations → `classes`.

### DopBase (secrets)

Recommended DopBase environment: `auth/development`. Secrets to store:
`AUTH_HYDRA_CLIENT_SECRET`, `AUTH_DATABASE_URL`, `AUTH_PLUNK_API_KEY`,
`AUTH_INTERNAL_SECRET`, optional `AUTH_LEGACY_JWT_SECRET`.

### Plunk (transactional email)

Password reset and invitation emails use self-hosted Plunk `POST /v1/send`
with transient template data. The forgot-password email renders the
tenant-aware template at `infra/plunk/templates/password-reset.html`
(`AUTH_PLUNK_PASSWORD_RESET_TEMPLATE_ID`, default
`11111111-1111-4111-8111-111111111111`) with `name`, `email`, `reset_url`,
`login_url`, `expires_minutes`, `tenant`, and `year`. Local capture:
`COMPOSE_PROFILES=sso,email docker compose up -d` starts Plunk plus Mailpit
(`http://127.0.0.1:8026`).

### Database

The service owns `edulink_auth` (`auth_users`,
`auth_password_reset_tokens`, `auth_sessions`, `auth_invitations`,
`auth_activation_codes`, `auth_audit_logs`). Compose creates `auth-postgres`
on host port `5437`.

Init scripts only run on a fresh volume. For an existing volume apply new
migrations once:

```bash
docker compose exec -T auth-postgres psql -U auth -d edulink_auth \
  < apps/auth/migrations/0003_identity_core.sql
docker compose exec -T auth-postgres psql -U auth -d edulink_auth \
  < apps/auth/migrations/0004_token_version.sql
docker compose exec -T auth-postgres psql -U auth -d edulink_auth \
  < apps/auth/migrations/0005_session_lifecycle.sql
docker compose exec -T auth-postgres psql -U auth -d edulink_auth \
  < apps/auth/migrations/0006_mfa_email_verification.sql
```

`AUTH_USER_STORE`: `postgres` (production/compose) or `memory` (dev/test only).

## API examples

### Login

```http
POST /api/v1/auth/login
Content-Type: application/json

{
  "tenant": "demo",
  "identifier": "owner@demo.sch.id",
  "password": "demo-password",
  "role": "owner"
}
```

`role` is optional; when present it must be assigned to the user. Response:
tokens + `subject`, `session_id`, `tenant`, `organization_id`, `role`, `roles`.

### Introspect

```http
POST /api/v1/auth/introspect
Content-Type: application/x-www-form-urlencoded

token=<access token>
```

Returns `200` with `active: true/false` and normalized claims (see contract
above). Missing/empty token returns `400 VALIDATION_FAILED`; Hydra outage
returns `502 HYDRA_UNAVAILABLE`.

### Me

```http
GET /api/v1/auth/me
Authorization: Bearer <access token>
```

Returns profile fields, `roles`, `role`, `permissions`, `schools`,
`accessible_schools`, `accessible_school_ids`, `classes`.

### Change password

```http
POST /api/v1/auth/change-password
Authorization: Bearer <access token>
Content-Type: application/json

{ "old_password": "...", "new_password": "..." }
```

(`oldPassword`/`newPassword` aliases accepted.)

### Sessions

```http
GET /api/v1/auth/sessions
POST /api/v1/auth/sessions/{id}/revoke
POST /api/v1/auth/sessions/revoke-all
Content-Type: application/json
{ "keep_current": true }
```

### Invitations

```http
POST /api/v1/auth/invitations
Authorization: Bearer <admin token>
Content-Type: application/json

{
  "full_name": "Budi Santoso",
  "email": "budi@demo.sch.id",
  "phone": "0812...",
  "role": "teacher",
  "school_id": "<school uuid>"
}

POST /api/v1/auth/invitations/accept
Content-Type: application/json

{ "token": "<invitation token>", "password": "..." }
```

Organization-level roles (`owner`, `admin`, `treasurer`) must omit `school_id`;
school-level roles require `school_id`. The creation/resend response includes
the raw token once and also sends an invitation email via Plunk.

### Activation codes

```http
POST /api/v1/auth/activation/issue
Authorization: Bearer <admin token>
Content-Type: application/json

{ "role": "student", "school_id": "<uuid>", "target_nis": "...", "email": "..." }

POST /api/v1/auth/activation/accept
Content-Type: application/json

{ "code": "EDUXXXXXX", "password": "..." }
```

### Admin user operations

All require a bearer token with the matching permission (`user.read`,
`user.create`, `user.update`, `user.delete`, `user.reset_password`):

```http
GET    /api/v1/auth/users?search=budi&limit=50&offset=0
PATCH  /api/v1/auth/users/{id}
POST   /api/v1/auth/users/import
POST   /api/v1/auth/users/{id}/request-password-reset
POST   /api/v1/auth/users/{id}/deactivate
POST   /api/v1/auth/users/{id}/reactivate
```

`importUsers` accepts a JSON array or `{ "users": [...] }` and reports per-row
`created` / `skipped` / `error` outcomes.

### Internal role sync

```http
POST /api/v1/auth/internal/roles/sync
X-Internal-Secret: <internal secret>
Content-Type: application/json

{
  "user_id": "<uuid>",
  "organization_id": "<uuid>",
  "roles": ["owner", "teacher"],
  "schools": ["<school uuid>"],
  "classes": ["<class uuid>"]
}
```

`roles` also accepts `[{ "role": "teacher", "school_id": "<uuid>" }]`.

## Running

```bash
# From repo root: starts auth + auth-postgres + Hydra SSO infra
COMPOSE_PROFILES=sso docker compose up -d auth hydra

# Register Hydra client once Hydra is ready
docker compose --profile sso run --rm auth /app/hydra-register

# Health check
curl http://localhost:8102/healthz
```

For local Go development (requires Go 1.26+):

```bash
cd apps/auth
go run ./cmd/auth
```

## Testing (Test Pyramid)

```bash
make test-unit      # unit: config, password, biz, usecases, backfill merge
make test-feature   # Kratos HTTP + fake Hydra/Plunk: all endpoints, lockout, sync
make test-e2e       # real Hydra/Plunk/Mailpit/Postgres (build tag e2e)
make test           # unit + feature
```

Feature coverage includes: login/refresh/logout across every role,
introspect contract (arrays + org aliases + cache), `/me`, change-password
session revocation, sessions list/revoke/revoke-all, invitations
create/list/resend/cancel/accept, activation issue/accept, admin user
update/import/reset/deactivate/reactivate, internal role sync, lockout/IP
throttle, and audit events. E2E additionally verifies auth introspection with
real Hydra and idempotent backfill against Postgres (gated by
`AUTH_E2E_SOURCE_DATABASE_URL`).
