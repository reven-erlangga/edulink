# Access · RBAC Service

Rust + Rocket service that owns role-based access control (RBAC) for EduLink
foundations (yayasan): the default role catalog (seeder), per-foundation user
role assignments, and permission checks.

## Stack

| Layer | Choice |
|---|---|
| Language | Rust (edition 2021) |
| Web framework | Rocket 0.5 (HTTP/JSON) |
| Metadata store | PostgreSQL via SQLx (`roles`, `user_roles` tables) |
| Auth | Bearer token verification — legacy HS256 JWT (`iss=edulink`) + Ory Hydra OAuth2 introspection (tokens issued by the `auth` service) |
| Secrets | DopBase (`access/development`) |

## Default Roles (seeder)

The service seeds four default roles idempotently on startup (and through
`POST /api/v1/access/seed/default`):

| Role | Display name | Permissions |
|---|---|---|
| `student` | siswa | `student.view_own_data`, `attendance.view_own` |
| `teacher` | guru | `class.manage`, `subject.view`, `attendance.take`, `material.upload` |
| `parent` | ortu | `student.view_own_data`, `attendance.history.view`, `school.announcement.view` |
| `owner` | pemilik | `role.assign`, `role.revoke`, `user.manage`, `organization.manage`, `setting.view`, `setting.edit` (owner passes every permission check) |

## Feature Layout

```text
apps/access/
├── Cargo.toml, Cargo.lock, Rocket.toml
├── configs/config.yaml             # non-secret defaults; ACCESS_* env overrides
├── migrations/0001_create_access_rbac.sql
├── src/
│   ├── main.rs, lib.rs             # entrypoint + Rocket app factory
│   ├── config.rs, error.rs         # config loader, AccessError -> JSON response
│   ├── auth.rs                     # HS256 + Hydra introspection verifier and Rocket guard
│   └── features/access/
│       ├── domain/mod.rs           # Role, PermissionSet, RoleDefinition, PermissionCheck, rules
│       ├── application/mod.rs      # RoleRepository port, use cases, AccessService
│       ├── infrastructure/         # PostgreSQL + in-memory repository adapters
│       └── api.rs                  # Rocket routes and DTOs
└── tests/
    ├── common/mod.rs
    ├── unit_access.rs              # domain, use cases, config, token verifier
    ├── feature_access.rs           # Rocket HTTP features with in-memory repository
    └── e2e_access.rs               # E2E against real PostgreSQL (ACCESS_E2E=1)
```

## Endpoints

All `/api/v1/access/*` routes require `Authorization: Bearer <token>`. The
caller identity (`sub`) and foundation (`org`) are taken from the verified
token — never from the request body.

| Method | Path | Description |
|---|---|---|
| `GET` | `/healthz` | Liveness + DB readiness (public) |
| `GET` | `/api/v1/access/roles` | List role catalog from the database |
| `GET` | `/api/v1/access/roles/default` | Default role definitions (seeder payload) |
| `POST` | `/api/v1/access/roles/assign` | Body `{ "user_id": UUID, "role": "student" }` — requires `role.assign` (owner) |
| `POST` | `/api/v1/access/roles/revoke` | Body `{ "user_id": UUID, "role": "student" }` — requires `role.revoke` (owner); cannot revoke own owner role |
| `GET` | `/api/v1/access/permissions/check?user_id=UUID&action=class.manage` | Check whether a user has an action |
| `GET` | `/api/v1/access/users/by-role/<role>` | List users holding a role in the caller's foundation |
| `POST` | `/api/v1/access/seed/default` | Seed default roles; if the foundation has no owner yet, the caller becomes owner when the token carries an `owner` role |

Error bodies are JSON: `{"error": {"code": "PERMISSION_DENIED", "message": "..."}}`
with stable codes such as `TOKEN_INVALID`, `TOKEN_EXPIRED`, `PERMISSION_DENIED`,
`VALIDATION_FAILED`, `STORAGE_ERROR`, `SERVICE_UNAVAILABLE`.

## Auth Integration

`auth` (`apps/auth`, Ory Hydra) issues OAuth2 access tokens for login/refresh.
`access` is a resource server and verifies tokens in either of two formats:

1. **Legacy HS256 JWT** (`iss=edulink`, `typ=access`, `sub`, `org`) signed with
   `ACCESS_JWT_SECRET` — the same shared scheme used by the backend and the
   other microservices.
2. **Hydra OAuth2 access token** (opaque) — verified via Hydra token
   introspection at `ACCESS_HYDRA_INTROSPECTION_URL`
   (`http://hydra:4445/admin/oauth2/introspect`) using the `edulink-access`
   OAuth2 client credentials, cached for at most 30 seconds. Register the
   client with `backend/scripts/register_hydra_clients.py`.

When introspection is configured with `ACCESS_HYDRA_AUDIENCE`, the token `aud`
must include it.

## Data Ownership

Owns the `roles` and `user_roles` tables in the `edulink_access` database. No
service writes these tables directly; other services call this API to check
permissions or manage role assignments.

## Configuration & DopBase Secrets

`configs/config.yaml` holds non-secret development defaults. Runtime values and
secrets are injected by DopBase when the service starts through
`dopbase run access/development -- access`. Compose passes `DOPBASE_SERVER`,
`DOPBASE_ENV`, `DOPBASE_TOKEN`, plus the `ACCESS_*` overrides.

| Key | Example / notes |
|---|---|
| `ACCESS_DATABASE_URL` | `postgres://access:access@access-postgres:5432/edulink_access` |
| `ACCESS_DATABASE_MAX_CONNECTIONS` | `10` |
| `ACCESS_HTTP_ADDR` | `0.0.0.0:8111` |
| `ACCESS_JWT_SECRET` | Shared HS256 secret (same as backend/other services) |
| `ACCESS_JWT_ISSUER` | `edulink` |
| `ACCESS_JWT_AUDIENCE` | empty by default |
| `ACCESS_JWT_LEEWAY_SECS` | `0` |
| `ACCESS_DEFAULT_ORG_ID` | Fallback org UUID when a token omits `org` |
| `ACCESS_HYDRA_INTROSPECTION_URL` | `http://hydra:4445/admin/oauth2/introspect` (empty disables introspection) |
| `ACCESS_HYDRA_CLIENT_ID` | `edulink-access` |
| `ACCESS_HYDRA_CLIENT_SECRET` | `dev-only-hydra-access-secret` |
| `ACCESS_HYDRA_ISSUER` | `http://localhost:4444/` |
| `ACCESS_HYDRA_AUDIENCE` | `https://api.edulink.id` (optional) |

## Running

```bash
# dev (requires PostgreSQL at ACCESS_DATABASE_URL)
cargo run

# tests
cargo test                       # unit + feature tests (hermetic)
ACCESS_E2E=1 cargo test --test e2e_access   # real PostgreSQL at :5444

# compose (profile access)
docker compose -f apps/access/docker-compose.yml --profile access up --build
```
