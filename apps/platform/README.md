# Platform Service

Go **Kratos** platform microservice (feature-driven) that owns platform
identity/school data and the merged S4 School Admin **People + Operations**
scope: `users`, `staff`, `students`, `parents`, `teachers`, guardian links
(`guardians`), `codes`, student imports/exports, `admissions`,
`attendances`, `leaves`, `extracurriculars`, and `tasks`,
plus `tickets`, `settings`, `profile`, and `schoolsettings` (schools/classes,
config registry/overrides in `settings`, attendance geofence, voice consent,
consent overview).

Finance (`bill_types`, `student_bills`, `payments`, Midtrans webhook) is **not**
part of this service; it remains in `apps/finance`.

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
| `schoolsettings` | `school`, `class`, `consent` + config rows in `settings` (scopes `registry`, `organization`, `school`) | Schools/classes, config registry (72 seeded keys) + org/school overrides with type/range coercion, school & class attendance geofence, voice consent policy status/record, consent overview with active policies/per-school status, generic consent record; JWT `org` + `schools` scope and role permissions (`owner`/`admin`/`principal`/`superadmin`) |
| `teachers` | `teachers` | 1:1 with `users` (`user_id` unique), NIP unique when set, active flag, list/search/pagination, lookup by user |
| `guardians` | `guardians` | Student ↔ guardian (parent) link/unlink, link listing by student/guardian, `my-children` for the authenticated parent |
| `activation` | `codes` | Issue single-use activation codes (`EDU-XXXX-XXXX`, role `student`/`parent`, optional student/guardian link, expiry), list/filter, activate/mark used, revoke |
| `studentimports` | `students` | CSV template, preview (validation/duplicates/existing NIS), confirm (creates placeholder users + student profiles), CSV export |
| `operations` | `admissions`, `attendances`, `leaves`, `extracurriculars`, `tasks` | PPDB submit/list/get/status/convert, staff attendance check-in/out upsert, teacher leave request + status, extracurriculars, staff tasks (+ `my-tasks`) |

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
│   │   ├── teachers/                      # School Admin (People) HTTP/JSON
│   │   ├── guardians/                     # guardian links + my-children
│   │   ├── activation/                    # activation codes
│   │   ├── studentimports/                # CSV preview/confirm/export
│   │   ├── operations/                    # PPDB, staff attendance, leaves, extracurriculars, tasks
│   │   └── profile/
│   ├── server/                            # Kratos HTTP/gRPC servers + auth filter/interceptor
│   └── shared/                            # apperr, authctx, grpcx, httpx, pagination,
│                                          # pgxerr, protoconv, repoerr, validate
├── migrations/0001_init.sql               # six tables, enum, constraints, indexes
├── migrations/0002_settings_module.sql    # settings.module + nullable value
├── migrations/0003_school_settings.sql    # school settings tables + 72 config registry keys
├── migrations/0004_school_admin.sql       # merged School Admin people/operations tables (single-word names)
├── migrations/0005_rename_tables.sql      # rename legacy multi-word School Admin tables
├── migrations/0006_config_settings.sql    # unify config registry/overrides into settings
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
| Teachers | `POST/GET /teachers`, `GET /teachers/by-user/{user_id}`, `GET/PUT/DELETE /teachers/{id}` | HTTP/JSON only |
| Guardian links | `POST/GET /students/{student_id}/guardians`, `DELETE /students/{student_id}/guardians/{guardian_id}`, `GET /guardians/{guardian_id}/students`, `GET /my-children` | HTTP/JSON only |
| Activation codes | `POST/GET /activation-codes`, `POST /activation-codes/activate`, `DELETE /activation-codes/{id}` | HTTP/JSON only; durable activation workflow on Temporal task queue `platform-activation` (see below) |
| Student imports | `GET /student-imports/template`, `POST /student-imports/preview`, `POST /student-imports/confirm`, `GET /student-imports/export` | HTTP/JSON only |
| PPDB | `POST/GET /ppdb/applications`, `GET /ppdb/applications/{id}`, `PATCH /ppdb/applications/{id}/status`, `POST /ppdb/applications/{id}/convert` | HTTP/JSON only |
| Staff attendance | `POST/GET /staff-attendances` | HTTP/JSON only |
| Teacher leaves | `POST/GET /teacher-leaves`, `PATCH /teacher-leaves/{id}/status` | HTTP/JSON only |
| Extracurriculars | `POST/GET /extracurriculars` | HTTP/JSON only |
| Staff tasks | `POST/GET /staff-tasks`, `GET /my-tasks`, `PATCH /staff-tasks/{id}/status`, `DELETE /staff-tasks/{id}` | HTTP/JSON only |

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
| `PLATFORM_TEMPORAL_ADDRESS` | empty (disabled) | e.g. `temporal:7233`; enables the activation workflow worker |
| `PLATFORM_TEMPORAL_NAMESPACE` | `default` | Temporal namespace |
| `PLATFORM_SMTP_HOST` / `PLATFORM_SMTP_PORT` | empty / `1025` | transactional email SMTP (Mailpit in dev) |
| `PLATFORM_MAIL_FROM` | `no-reply@edulink.local` | sender address |
| `PLATFORM_ACTIVATION_BASE_URL` | `http://localhost:4321` | public base used for copyable activation links |

### Activation workflow (Temporal)

Issuing a code (`POST /activation-codes`, optionally with
`recipient_email`/`recipient_name`/`subdomain`) starts the durable
`ActivationWorkflow` (`internal/feature/activation/workflow`) on task queue
`platform-activation`:

1. `SendActivationEmail` activity emails the activation link; the issue/list
   responses also carry `activation_url` so the admin can copy the link.
2. The workflow waits for the `completed` signal (sent by
   `POST /activation-codes/activate` once the student/parent finishes in the
   app), a `revoked` signal, or the code expiry timer.
3. On completion it runs `SendConfirmationEmail`; on expiry it runs
   `ExpireActivationCode` and marks the code `expired`.

When `PLATFORM_TEMPORAL_ADDRESS` is empty the workflow is disabled and codes
still issue/activate without email automation. The worker runs inside the
platform process; Temporal itself comes from `infra/temporal`
(`temporal:7233`, UI `:8083`).

Completion bridge: the tenant backend finishes student/parent activation in
the tenant DB (account + role + consent), then POSTs
`/activation-codes/signal-completed` with the `X-Internal-Secret` header
(`PLATFORM_INTERNAL_SECRET`, shared with the backend's
`EDULINK_PLATFORM_INTERNAL_SECRET`). The platform marks its code used and
signals the workflow, which sends the confirmation email. The bridge is
best-effort: activation success never depends on it.

### DopBase

The container entrypoint loads secrets when `DOPBASE_ENV` and `DOPBASE_TOKEN`
are set: `dopbase run "$DOPBASE_ENV" -- "$@"`. Recommended environment:
`platform/development`, storing `PLATFORM_JWT_SECRET` (and optionally
`PLATFORM_DATABASE_URL`).

## Database

PostgreSQL database `edulink_platform` with single-word tables:

- `users` (unique platform email index)
- `staff` (`user_id` unique FK → `users` ON DELETE CASCADE, unique NIP when set)
- `students` (`user_id` unique FK → `users` ON DELETE CASCADE, unique NIS, unique NISN when set)
- `parents` (`user_id` unique FK → `users` ON DELETE CASCADE)
- `teachers` (`user_id` unique FK → `users` ON DELETE CASCADE, unique NIP when set)
- `guardians` (student ↔ parent link, primary flag)
- `codes` (activation codes)
- `admissions` (PPDB applications)
- `attendances` (staff check-in/check-out per day)
- `leaves` (teacher leave requests)
- `extracurriculars`
- `tasks` (staff tasks)
- `settings` (all configuration: `scope='platform'` generic settings, `scope='registry'` 72 config keys/defaults incl. attendance geofence/voice/QR/check-in, `scope='organization'`/`'school'` overrides; `value` JSONB, `type` TEXT)
- `tickets` (`created_by`/`assigned_to` FK → `users` ON DELETE SET NULL)
- `school` (`id`, `org_id`, `name`, `code`, geofence point/radius)
- `class` (`id`, `org_id`, `school_id`, `name`, `room_name`, geofence override, homeroom teacher)
- `consent` (consent records incl. `attendance_voice_policy` and guardian consents)

Deleting a user cascades to its 1:1 relation rows and keeps tickets with null
references. Apply the schema:

```bash
# Compose mounts migrations/0001..0006 + seed scripts into platform-postgres
docker compose --profile platform up -d platform-postgres platform

# Or apply manually to an existing database
for f in apps/platform/migrations/*.sql apps/platform/scripts/seed_settings.sql; do
  psql "postgres://platform:platform@127.0.0.1:5438/edulink_platform?sslmode=disable" -f "$f"
done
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
  go test -tags integration -count=1 -v ./tests/integration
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
