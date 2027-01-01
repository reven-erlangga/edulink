# Auth Service

Go **Kratos** auth service (feature-driven) that owns credential login,
token refresh, logout, and forgot/reset password through **Ory Hydra** SSO and
**Plunk** transactional email.

This service is the initial Go Kratos slice of the auth/identity domain. It owns
its own PostgreSQL database and never shares tables with other services.

## Features

- `POST /api/v1/auth/login` — verify credentials (Argon2id), resolve role, run
  Hydra OAuth2 Authorization Code + PKCE flow server-side, and return
  Hydra-issued tokens.
- `POST /api/v1/auth/refresh` — rotate tokens via Hydra `refresh_token` grant.
- `POST /api/v1/auth/logout` — revoke access/refresh tokens at Hydra and delete
  Hydra login sessions; optionally return an RP-initiated logout URL.
- `POST /api/v1/auth/forgot-password` — issue a single-use, hashed reset token
  and email the reset link via Plunk. Unknown/inactive accounts and cooldown
  suppression return the same generic response (enumeration-safe).
- `POST /api/v1/auth/reset-password` — validate a single-use token, store the
  new Argon2id password hash, consume all outstanding reset tokens, and
  best-effort delete Hydra login sessions.
- `GET /healthz` — liveness probe.

## Supported Roles

`owner`, `admin`, `principal`, `treasurer`, `finance`, `librarian`, `staff`,
`it`, `teacher`, `student`, `parent`.

## Layout

```text
apps/auth/
├── cmd/auth/                    # service entrypoint (Kratos app)
├── cmd/hydra-register/          # register/update this service's Hydra OAuth client
├── configs/config.yaml          # default config (env overrides supported)
├── internal/
│   ├── conf/                    # config loader (YAML + env)
│   ├── feature/auth/
│   │   ├── biz/                 # entities, repository contracts, usecases
│   │   ├── data/                # Hydra client, memory/Postgres user repos
│   │   └── service/             # Kratos HTTP handlers
│   ├── server/                  # Kratos HTTP server + middleware
│   ├── shared/apperr/           # typed application errors
│   └── shared/password/         # Argon2id PHC hash/verify (argon2-cffi compatible)
├── migrations/
│   ├── 0001_init.sql            # auth users schema
│   └── 0002_password_reset.sql  # single-use password reset tokens

├── scripts/seed_dev_users.sql   # dev-only role fixtures (password demo-password)
├── tests/                       # Test Pyramid layout: unit, feature, e2e
│   ├── unit/                    # config, password, biz, data unit tests
│   ├── feature/                 # HTTP service feature tests with fake Hydra/Plunk
│   └── e2e/                     # real Hydra + Plunk + Mailpit E2E (build tag e2e)
├── Makefile                     # Test Pyramid + ReportPortal test targets
├── Dockerfile
└── docker-compose.yml           # auth + auth-postgres + shared dopbase/hydra/plunk
```

## Integrations

### Ory Hydra (SSO)

The service acts as an OAuth2 client and Hydra login/consent provider helper:

1. Calls Hydra authorize with PKCE.
2. Accepts the Hydra login challenge with subject + session claims
   (`tenant`, `org_id`, `email`, `role`, `roles`, `name`, `user_id`).
3. Follows Hydra's authorization redirect, accepts consent if required.
4. Exchanges the authorization code at Hydra token endpoint.

Environment variables (defaults in `configs/config.yaml`):

- `AUTH_HYDRA_PUBLIC_URL`
- `AUTH_HYDRA_INTERNAL_URL`
- `AUTH_HYDRA_ADMIN_URL`
- `AUTH_HYDRA_ISSUER`
- `AUTH_HYDRA_CLIENT_ID` (default `edulink-auth`)
- `AUTH_HYDRA_CLIENT_SECRET`
- `AUTH_HYDRA_REDIRECT_URI`
- `AUTH_HYDRA_AUDIENCE`
- `AUTH_HYDRA_SCOPES` (comma-separated, default `openid,offline_access`)

Register/update the Hydra client after Hydra is running:

```bash
# with Go installed
go run ./cmd/hydra-register

# or inside the container
docker compose --profile sso run --rm auth /app/hydra-register
```

### DopBase (secrets)

The container uses the same DopBase entrypoint pattern as other EduLink
services: when `DOPBASE_ENV` and `DOPBASE_TOKEN` are set, the entrypoint runs
`dopbase run "$DOPBASE_ENV" -- "$@"` before starting the binary.

Recommended DopBase environment: `auth/development`.

Secrets to store there:

- `AUTH_HYDRA_CLIENT_SECRET` (preferred over the dev fallback in config)
- optionally `AUTH_DATABASE_URL`

In development without DopBase, `configs/config.yaml` provides dev-only
fallbacks. Never use those defaults in production.

### Plunk (transactional email)

Password reset emails are delivered through the self-hosted Plunk module in
`infra/plunk` (Compose profile `email`). The service calls `POST /v1/send` with
the seeded reset template and transient data (`name`, `reset_url`,
`expires_minutes`, `tenant`).

Environment variables (defaults in `configs/config.yaml`):

- `AUTH_PLUNK_URL` (default `http://localhost:8092`, Compose `http://plunk:80`)
- `AUTH_PLUNK_API_KEY` (store in DopBase `auth/development`)
- `AUTH_PLUNK_TEMPLATE_ID`
- `AUTH_PLUNK_FROM_EMAIL`
- `AUTH_PLUNK_FROM_NAME`
- `AUTH_PLUNK_TIMEOUT`

Password reset policy:

- `AUTH_PASSWORD_RESET_URL` (frontend reset page base URL; `?token=` is appended)
- `AUTH_PASSWORD_RESET_TTL` (default `30m`)
- `AUTH_PASSWORD_RESET_COOLDOWN` (per-user email cooldown, default `60s`)
- `AUTH_PASSWORD_MIN_LENGTH` (default `8`)

Local development capture: `COMPOSE_PROFILES=sso,email docker compose up -d`
starts Plunk plus its local Mailpit (`http://127.0.0.1:8026`). See
`infra/plunk/README.md`.

### Database

The service owns PostgreSQL database `edulink_auth` (`auth_users`,
`auth_password_reset_tokens` tables).
Compose provisioning (`apps/auth/docker-compose.yml`) creates `auth-postgres`
on host port `5437` and seeds one dev user per role with password
`demo-password`.

Init scripts only run on a fresh `auth-pgdata` volume. For an existing local
volume created before `0002_password_reset.sql`, apply the migration once:

```bash
docker compose exec -T auth-postgres psql -U auth -d edulink_auth \
  < apps/auth/migrations/0002_password_reset.sql
```

`AUTH_USER_STORE`:

- `postgres` — production/compose; requires `AUTH_DATABASE_URL`
- `memory` — dev/test only; loads in-memory demo users (warns on startup)

## API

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

```json
{
  "access_token": "...",
  "refresh_token": "...",
  "id_token": "...",
  "token_type": "bearer",
  "expires_in": 899,
  "scope": "openid offline_access",
  "subject": "00000000-0000-0000-0000-000000000101",
  "tenant": "demo",
  "organization_id": "00000000-0000-0000-0000-000000000001",
  "role": "owner",
  "roles": ["owner"]
}
```

### Refresh

```http
POST /api/v1/auth/refresh
Content-Type: application/json

{ "refresh_token": "..." }
```

### Logout

```http
POST /api/v1/auth/logout
Content-Type: application/json

{
  "access_token": "...",
  "refresh_token": "...",
  "id_token_hint": "...",
  "post_logout_redirect_uri": "http://localhost:4321/auth/login"
}
```

`subject` may be supplied explicitly; otherwise the service resolves it by
introspecting the access token before revoking. Response includes
`{"status":"ok","subject":"...","logout_url":"..."}` when logout redirect
parameters are supplied.

### Forgot password

```http
POST /api/v1/auth/forgot-password
Content-Type: application/json

{
  "tenant": "demo",
  "email": "owner@demo.sch.id"
}
```

`identifier` is accepted as an alias for `email`. The response is always the
generic message `Jika email terdaftar, tautan reset password telah dikirim` for
known/unknown, active/inactive, cooldown-suppressed accounts and runtime email
failures, so callers cannot enumerate accounts. Validation errors (`400`) and
unconfigured reset services (`503`) are returned normally.

### Reset password

```http
POST /api/v1/auth/reset-password
Content-Type: application/json

{
  "token": "<raw token from email link>",
  "password": "new-password"
}
```

`new_password` is accepted as an alias for `password`. Invalid, expired,
already-consumed, or inactive-user tokens return `400 RESET_TOKEN_INVALID`.
Passwords shorter than `AUTH_PASSWORD_MIN_LENGTH` return `400 VALIDATION_FAILED`.
A successful reset consumes every outstanding token for that user and clears
Hydra login sessions.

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
# Unit layer (majority): config, password, biz, and data packages
make test-unit
# or: go test -count=1 ./tests/unit/...

# Feature layer: Kratos HTTP + fake Hydra/Plunk across every role
make test-feature
# or: go test -count=1 ./tests/feature/...

# E2E layer: real Ory Hydra public :4444 / admin :4445, real Plunk :8092,
# Plunk Mailpit capture API :8026, and auth Postgres :5437
# Start dependencies first: COMPOSE_PROFILES=sso,email docker compose up -d
make test-e2e
# or: AUTH_E2E_HYDRA_PUBLIC_URL=http://localhost:4444 \
#     AUTH_E2E_HYDRA_ADMIN_URL=http://127.0.0.1:4445 \
#     AUTH_E2E_PLUNK_URL=http://localhost:8092 \
#     AUTH_E2E_MAILPIT_URL=http://127.0.0.1:8026 \
#     AUTH_E2E_DATABASE_URL=postgres://auth:auth@127.0.0.1:5437/edulink_auth?sslmode=disable \
#     go test -tags e2e -count=1 -v ./tests/e2e

# All unit + feature tests
make test
```

ReportPortal reporting (optional; requires ReportPortal running and env set):

```bash
make test-report-unit
make test-report-feature
make test-report-e2e
make test-report
```

See `.agents/rules/testing.md` and `scripts/reportportal/`.

Test coverage:

- **Unit** (`tests/unit/`):
  Argon2id compatibility with Python argon2-cffi, login per role, credential
  errors, role validation, refresh, logout revocation/session deletion, reset
  token hashing/cooldown/single-use semantics, enumeration-safe forgot-password
  orchestration, Plunk client request/response handling, and config validation.
- **Feature** (`tests/feature/service/http_feature_test.go`):
  full Kratos HTTP server with fake Hydra and fake Plunk HTTP servers;
  login/refresh/logout across every supported role, forgot-password generic
  responses + actual reset link capture, reset-password login with the new
  password, old password rejection, token reuse/expiry, short password, and
  error mapping.
- **E2E** (`tests/e2e`): real Ory Hydra instance, temporary client registration,
  authorization-code + PKCE flow per role, token introspection, refresh, logout
  revocation, post-logout refresh rejection, real Plunk + Mailpit
  forgot/reset-password delivery, and full reset flow against the Postgres
  `auth_password_reset_tokens` schema (hashed storage, cooldown, consume).
