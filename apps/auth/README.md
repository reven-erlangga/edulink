# Auth Service

Go **Kratos** auth service (feature-driven) that owns credential login,
token refresh, and logout through **Ory Hydra** SSO.

This service is the initial Go Kratos slice of the auth/identity domain. It owns
its own PostgreSQL database and never shares tables with other services.

## Features

- `POST /api/v1/auth/login` — verify credentials (Argon2id), resolve role, run
  Hydra OAuth2 Authorization Code + PKCE flow server-side, and return
  Hydra-issued tokens.
- `POST /api/v1/auth/refresh` — rotate tokens via Hydra `refresh_token` grant.
- `POST /api/v1/auth/logout` — revoke access/refresh tokens at Hydra and delete
  Hydra login sessions; optionally return an RP-initiated logout URL.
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
├── migrations/0001_init.sql     # own auth database schema
├── scripts/seed_dev_users.sql   # dev-only role fixtures (password demo-password)
├── tests/e2e/                   # real Ory Hydra E2E tests (build tag e2e)
├── Dockerfile
└── docker-compose.yml           # auth + auth-postgres + shared dopbase/hydra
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

### Database

The service owns PostgreSQL database `edulink_auth` (`auth_users` table).
Compose provisioning (`apps/auth/docker-compose.yml`) creates `auth-postgres`
on host port `5437` and seeds one dev user per role with password
`demo-password`.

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

## Testing

```bash
# Unit + feature tests (no external services)
go test ./...

# E2E tests against a real Ory Hydra instance
# Requires Hydra public :4444 and admin :4445 (COMPOSE_PROFILES=sso up hydra)
HYDRA_PUBLIC_URL=http://localhost:4444 \
AUTH_E2E_HYDRA_ADMIN_URL=http://127.0.0.1:4445 \
go test -tags e2e ./tests/e2e -v
```

Test coverage:

- **Unit** (`internal/shared/password`, `internal/feature/auth/biz`):
  Argon2id compatibility with Python argon2-cffi, login per role, credential
  errors, role validation, refresh, logout revocation/session deletion.
- **Feature** (`internal/feature/auth/service/http_feature_test.go`):
  full Kratos HTTP server with a fake Hydra server; login/refresh/logout across
  every supported role and error mapping.
- **E2E** (`tests/e2e`): real Ory Hydra instance, temporary client registration,
  authorization-code + PKCE flow per role, token introspection, refresh, logout
  revocation, and post-logout refresh rejection.
