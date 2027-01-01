# Platform Service

Go **Kratos** platform microservice (feature-driven) that owns the platform
control-plane data: `users`, `staff`, `students`, `parents`, `tickets`, and
`settings`, plus a `profile` feature, plus `schoolsettings` for school/class attendance geofence,
config registry/overrides, voice consent, and consent overview.

The service owns its own PostgreSQL database (`edulink_platform`), communicates
internally over gRPC, and exposes the same protobuf contract over HTTP/JSON
(`/api/v1`) and gRPC (`:9104`). Every relation between `users` and
`staff`/`students`/`parents` is **1:1**.

## Features

| Feature | Data | Highlights |
|---|---|---|
| `users` | `users` | email unique (case-insensitive), roles normalized lowercase, activate/deactivate, search + pagination |
| `staff` | `staff` | 1:1 with `users` (`user_id` unique), NIP unique when set, employment status (`active`, `on_leave`, `terminated`), `joined_at`, lookup by user |
| `students` | `students` | 1:1 with `users`, NIS required/unique, NISN unique when set, gender `L`/`P`, `birth_date`, 4-digit `entry_year`, lookup by user |
| `parents` | `parents` | 1:1 with `users`, relationship (`father`, `mother`, `guardian`, `other`, default `guardian`), lookup by user |
| `tickets` | `tickets` | `created_by` comes from the JWT identity, ticket number `TKT-YYYYMMDD-XXXX`, category/priority/status enums, resolved/closed timestamps, assignment |
| `settings` | `settings` | typed key/value config (`json`, `int`, `bool`, `text`, `string`, `float`), module grouping (default `core`), nullable `value` for keys seeded before being filled, key regex `^[a-z][a-z0-9_.-]*$`, localized `description` map, JSON value validated against `type` when set |
| `profile` | joins `users` + relations | `GET/PATCH/PUT /me` returns the current user with linked staff/student/parent; updates are patch-style (empty field leaves the value unchanged) |
| `schoolsettings` | `school`, `class`, `cfg_reg`, `cfg_ovr`, `consent` | Schools/classes, config registry (72 seeded keys) + org/school overrides with type/range coercion, school & class attendance geofence, voice consent policy status/record, consent overview with active policies/per-school status, generic consent record; JWT `org` + `schools` scope and role permissions (`owner`/`admin`/`principal`/`superadmin`) |

All timestamps are UTC and all user-facing error messages are in Indonesian.

## Layout

```text
apps/platform/
├── api/proto/platform/v1/platform.proto   # source of truth for messages + services
├── gen/platform/v1/platform.pb.go         # generated protobuf Go types (committed)
├── cmd/platform/main.go                   # Kratos app wiring (HTTP + gRPC)
├── configs/config.yaml                    # config defaults (env overrides)
├── internal/
│   ├── conf/                              # YAML + env loader
│   ├── feature/
│   │   ├── users/                         # biz / data (memory + postgres) / service
│   │   ├── staff/
│   │   ├── students/
│   │   ├── parents/
│   │   ├── tickets/
│   │   ├── settings/
│   │   ├── schoolsettings/                # biz / data (memory + postgres) / service
│   │   └── profile/
│   ├── server/                            # Kratos HTTP/gRPC servers + auth filter/interceptor
│   └── shared/                            # apperr, authctx, grpcx, httpx, pagination,
│                                          # pgxerr, protoconv, repoerr, validate
├── migrations/0001_init.sql               # six tables, enum, constraints, indexes
├── migrations/0002_settings_module.sql    # settings.module + nullable value
├── migrations/0003_school_settings.sql    # school settings tables + 72 config registry keys
├── scripts/seed_dev.sql                   # dev-only fixtures
├── scripts/seed_settings.sql              # default core school settings keys (NULL values)
├── tests/
│   ├── testutil/                          # JWT signing helper
│   ├── unit/                              # config, authctx, validate, usecases, repositories
│   ├── feature/                           # real Kratos HTTP + gRPC servers over memory repos
│   └── e2e/                               # real Postgres end-to-end (build tag e2e)
├── Makefile
├── Dockerfile
├── docker-entrypoint.sh
└── docker-compose.yml                     # platform + platform-postgres (:5438) + dopbase
```

## API

Base path: `/api/v1`. Every route below requires:

```http
Authorization: Bearer <access-token>
```

The token is an HS256 JWT verified with `PLATFORM_JWT_SECRET`,
`PLATFORM_JWT_ISSUER`, optional `PLATFORM_JWT_AUDIENCE`, and
`PLATFORM_JWT_LEEWAY`. `typ` must be empty or `access`; `sub` must be a UUID.
`GET /healthz` is public.

HTTP bodies and responses use **protojson with `UseProtoNames`** (snake_case),
and enums use protobuf enum names (for example `TICKET_STATUS_OPEN`,
`SETTING_TYPE_INT`). Ticket list query parameters also accept friendly names
(`status=open`, `category=technical`, `priority=high`).

| Resource | HTTP | gRPC service |
|---|---|---|
| Users | `POST/GET /users`, `GET/PUT/DELETE /users/{id}` | `edulink.platform.v1.UserService` |
| Staff | `POST/GET /staff`, `GET/PUT/DELETE /staff/{id}`, `GET /staff/by-user/{user_id}` | `StaffService` |
| Students | `POST/GET /students`, `GET/PUT/DELETE /students/{id}`, `GET /students/by-user/{user_id}` | `StudentService` |
| Parents | `POST/GET /parents`, `GET/PUT/DELETE /parents/{id}`, `GET /parents/by-user/{user_id}` | `ParentService` |
| Tickets | `POST/GET /tickets`, `GET/PUT/DELETE /tickets/{id}` | `TicketService` |
| Settings | `POST/GET /settings`, `GET/PUT/DELETE /settings/{key}` | `SettingService` |
| School settings | `POST/GET /schools`, `GET /schools/{id}`, `POST/GET /classes`, `GET /classes/{id}`, `GET /classes?school_id=`, `GET/PUT /school-settings/config[/{key}]`, `GET/PUT /school-settings/geofence/{school_id}`, `PUT /school-settings/classes/{class_id}/geofence`, `GET/POST /school-settings/voice-consent/{school_id}`, `GET /school-settings/consent-overview`, `POST /school-settings/consents` | HTTP/JSON only |
| Profile | `GET/PATCH/PUT /me`, aliases under `/profile/me` | `ProfileService` (`GetMe`, `UpdateProfile`) |

School settings consume JWT `org`/`organization_id` and `schools`/`accessible_schools` claims.
Create school/class requires `org.school.create`/`school.config.update`; principals
can update geofence and read consent overview; homeroom teachers can read geofence/
voice status and set their class geofence. Config keys follow the backend
`config_registry` definitions and support type coercion/range validation.

List endpoints accept `page` (default 1), `page_size` (default 20, max 100), and
`search`. Ticket lists also accept `status`, `category`, and `priority`.

### Examples

Create a setting:

```http
POST /api/v1/settings
Content-Type: application/json

{
  "key": "portal.max_operators",
  "name": "Batas Operator Portal",
  "description": {"id": "Jumlah maksimum operator", "en": "Maximum operators"},
  "value": 25,
  "type": "SETTING_TYPE_INT"
}
```

Create a ticket (creator is taken from the JWT `sub`):

```http
POST /api/v1/tickets
Content-Type: application/json

{
  "subject": "Tagihan ganda",
  "description": "Terjadi dua tagihan pada bulan ini",
  "category": "TICKET_CATEGORY_BILLING",
  "priority": "TICKET_PRIORITY_HIGH"
}
```

Update the current profile (empty fields stay unchanged):

```http
PATCH /api/v1/me
Content-Type: application/json

{ "full_name": "Nama Baru", "phone": "081200000001" }
```

gRPC clients call `/<package>.<Service>/<Method>`, for example
`/edulink.platform.v1.ProfileService/GetMe`, with the same
`authorization: Bearer <token>` metadata. Application errors map to stable
gRPC codes (`InvalidArgument`, `Unauthenticated`, `NotFound`,
`AlreadyExists`, `Internal`).

### Protobuf contract

`api/proto/platform/v1/platform.proto` defines all messages, enums
(`TicketCategory`, `TicketPriority`, `TicketStatus`, `SettingType`) and the
seven services. `settings.value` is a `google.protobuf.Value` so any supported
JSON value round-trips over both HTTP and gRPC. Regenerate Go types after
editing the contract:

```bash
cd apps/platform
protoc -I api/proto \
  --go_out=gen --go_opt=paths=source_relative \
  api/proto/platform/v1/platform.proto
```

## Configuration

`configs/config.yaml` holds dev defaults; environment variables override them:

| Env | Default | Notes |
|---|---|---|
| `PLATFORM_CONFIG_PATH` | `configs/config.yaml` | YAML path |
| `PLATFORM_HTTP_ADDR` | `:8104` | HTTP listen address |
| `PLATFORM_GRPC_ADDR` | `:9104` | gRPC listen address |
| `PLATFORM_HTTP_TIMEOUT` | `15s` | request timeout |
| `PLATFORM_DB_STORE` | `memory` | `postgres` in compose/prod; `memory` is dev/test only |
| `PLATFORM_DATABASE_URL` | — | required when `store=postgres` |
| `PLATFORM_JWT_SECRET` | dev fallback | store in DopBase `platform/development` |
| `PLATFORM_JWT_ISSUER` | `edulink` | JWT `iss` check |
| `PLATFORM_JWT_AUDIENCE` | empty | optional JWT `aud` check |
| `PLATFORM_JWT_LEEWAY` | `0s` | clock-skew allowance |

### DopBase

The container entrypoint loads secrets when `DOPBASE_ENV` and `DOPBASE_TOKEN`
are set: `dopbase run "$DOPBASE_ENV" -- "$@"`. Recommended environment:
`platform/development`, storing `PLATFORM_JWT_SECRET` (and optionally
`PLATFORM_DATABASE_URL`).

## Database

PostgreSQL database `edulink_platform` with core tables plus school settings tables:

- `users` (unique index on `lower(email)`)
- `staff` (`user_id` unique FK → `users` ON DELETE CASCADE, unique NIP when set)
- `students` (`user_id` unique FK → `users` ON DELETE CASCADE, unique NIS, unique NISN when set)
- `parents` (`user_id` unique FK → `users` ON DELETE CASCADE)
- `settings` (unique `key`, `value` JSONB, `type` enum)
- `tickets` (`created_by`/`assigned_to` FK → `users` ON DELETE SET NULL)
- `school` (`id`, `org_id`, `name`, `code`, geofence point/radius)
- `class` (`id`, `org_id`, `school_id`, `name`, `room_name`, geofence override, homeroom teacher)
- `cfg_reg` (config registry seed: 72 keys incl. attendance geofence/voice/QR/check-in)
- `cfg_ovr` (organization/school config overrides; JSONB values)
- `consent` (consent records incl. `attendance_voice_policy` and guardian consents)

Deleting a user cascades to its 1:1 relation rows and keeps tickets with null
references. Apply the schema:

```bash
# Compose mounts migrations/0001..0003 into platform-postgres on a fresh volume
docker compose --profile platform up -d platform-postgres platform

# Or apply manually to an existing database
psql "postgres://platform:platform@127.0.0.1:5438/edulink_platform?sslmode=disable" \
  -f apps/platform/migrations/0001_init.sql \
  -f apps/platform/migrations/0002_settings_module.sql \
  -f apps/platform/migrations/0003_school_settings.sql
```

## Running

```bash
# Local binary (memory store, dev seed not loaded)
cd apps/platform
go run ./cmd/platform

# Compose: platform + platform-postgres (:5438) + dopbase
COMPOSE_PROFILES=platform docker compose up -d platform-postgres platform
```

Compose starts the service with the Postgres store, the migration mounted, and
`scripts/seed_dev.sql` applied on a fresh volume (`edulink-platform-postgres`
container, host port `5438`). The service logs a warning when started with the
memory store.

## Testing

Test Pyramid layout (ReportPortal wrappers are the same as `apps/auth`):

```bash
cd apps/platform

# Unit tests (config, authctx, validate, usecases, memory repositories)
go test -count=1 ./tests/unit/...

# Feature tests (real Kratos HTTP + gRPC servers over memory repositories)
go test -count=1 ./tests/feature/...

# E2E tests (real Postgres; migration applied automatically)
PLATFORM_E2E_DATABASE_URL="postgres://platform:platform@127.0.0.1:5438/edulink_platform?sslmode=disable" \
  go test -tags e2e -count=1 -v ./tests/e2e
```

From the repository root:

```bash
pnpm test:platform          # unit + feature
pnpm test:platform:unit
pnpm test:platform:feature
pnpm test:platform:e2e      # requires Postgres on :5438 (or PLATFORM_E2E_DATABASE_URL)
```

Makefile equivalents: `make test`, `make test-unit`, `make test-feature`,
`make test-e2e`, and `make test-report{,-unit,-feature,-e2e}` for ReportPortal.

E2E tests are tagged `//go:build e2e` and read `PLATFORM_E2E_DATABASE_URL`
(default `postgres://platform:platform@127.0.0.1:5438/edulink_platform?sslmode=disable`).
They truncate core + school settings tables before each test and verify HTTP +
gRPC flows, school settings/config/consent flows, DB persistence, and cascade
deletes.
