# Academic Service

Go **Kratos** academic microservice (feature-driven) that owns curriculum
catalogs, academic periods, classes, teaching assignments, assessments,
grades, report cards, assignments, learning materials, learning-video
metadata, and **attendance** (sessions, records, QR/geofence check-in, live
monitoring, recap, offline sync, attachments/history, student/parent views).

The service owns its own PostgreSQL database (`edulink_academic`), communicates
internally over gRPC, and exposes the existing protobuf contract over HTTP/JSON
(`/api/v1`) and gRPC (`:9105`). Attendance is exposed over HTTP/JSON. It
intentionally has **no enrollment** domain: student, guardian, and enrollment
ownership remains with backend/platform services; attendance uses a minimal
class roster read-model (`roll`) synced from SIS/platform plus platform student/
guardian lookups.

## Features

| Feature | Data | Highlights |
|---|---|---|
| `academics` | `curr`, `year`, `term`, `subj`, `cls`, `teach`, `slot` | curriculum catalog, academic-year period wizard (60–400 days), semesters, subjects, classes, class-subject upsert, timetable slots with overlap conflict detection |
| `assessments` | `exam`, `grade`, `card` | assessments (`daily`/`midterm`/`final`/`remedial`), batch grade upsert (max 500 rows), remedial limit per subject, report cards with weighted final score and completeness gate, publish, PDF, student analytics, school export |
| `assignments` | `task`, `work`, `mat`, `file`, `vid` | assignments, student submissions (late detection), grading, class materials with attachment validation/cleanup, learning-video metadata and playback URLs (HLS/MP4/embed) |
| `attendance` | `ses`, `att`, `chk`, `afile`, `ahist`, `sync`, `roll`, `exc` | schedule-aware sessions (slot/lesson bounds, phase), bulk/single submit with edit reasons + history, dynamic HMAC QR tokens (`v1|session|bucket|sig`), server-side geofence (class override, platform school geofence fallback), late detection, live monitoring, monthly recap, offline last-write-wins sync with conflicts, evidence attachments via storage, student/parent views, check-in without enrollment via class roster read-model, izin/sakit excuses (`exc`) submitted by student/parent and decided by the class teacher |

All timestamps are UTC in storage; local date/time fields follow the configured
timezone. All user-facing messages are in Indonesian.

## Boundaries

**In scope**

- Curriculum, academic years, semesters, subjects, classes, teaching loads
- Timetable slots
- Assessments, grades, report cards, student analytics, school export
- Assignments, submissions, materials, learning-video metadata

**Out of scope**

- Enrollment (explicitly excluded; attendance uses the `roll` class roster read-model)
- CBT/proctoring (owned by `apps/cbt`)
- Student, guardian, teacher, and user master data (owned by platform)
- Notification/push delivery (academic only emits events to `apps/messaging`)
- Binary media transcoding and long-term media storage
- Billing and payments

## RBAC, scope & academic events (foundation audit)

Permissions come from `internal/shared/rbac` (mirrors the backend matrix);
school scope comes from JWT claims (`CanAccessSchool`). Audited behavior:

| Area | Admin (`owner`/`admin`/`principal`) | Teacher | Student | Parent |
|---|---|---|---|---|
| Academics (`academics`) | manage + read, school/org scope | `class.manage`/`subject.manage` per matrix + school scope | read own school (years/classes/subjects/curricula) | read own school |
| Assignments writes | school-wide | **only classes they teach, lead as homeroom, or hold a slot in** (`ClassTeacherAssigned`) | — | — |
| Assignment reads/submit | school-wide | taught classes (writes/submission lists) | own enrollments (`me` via platform student link; class membership is grade-derived — no enrollment table here, shortcut noted in repo) | linked children only (platform `GET /api/v1/my-children`) |
| Attendance writes | school-wide (`attendance.override` may also view live) | assigned classes only, slot teacher for slot sessions | check-in self + roster only | — |
| Attendance reads | school scope | assigned classes (sessions/roster/recap filtered) | roster classes, own records only | linked children on roster, own-child records only |
| Excuses (`izin`/`sakit`) | decide any class in scope | decide assigned classes | submit own | submit for linked child |

Cross-school callers get not-found/empty results; cross-student/cross-teacher
writes get `403 PERMISSION_DENIED` (covered by unit + feature + integration
tests in `tests/unit/biz/scope_events_test.go`, `tests/feature/scope_events_test.go`).

Events are forwarded best-effort to messaging `POST /api/v1/notifications`
(category = event type; failures never fail the originating write — no
retry/outbox yet):

| Event | Trigger | Recipient | Link |
|---|---|---|---|
| `assignment.created` | teacher/admin creates assignment | roster student users + linked guardian users of each roster student | `/assignments/{id}` |
| `assignment.graded` | teacher/admin grades submission | submission student user + linked guardian users | `/assignments/{id}` |
| `attendance.late` / `attendance.alpa` | record becomes `terlambat`/`alpa` (submit, single record, offline sync, late check-in) | student user from roster + linked guardian users | `/attendance/detail/{session_id}` |
| `attendance.excuse.submitted` | student/parent files an excuse | homeroom + teaching-load + slot teachers of the class | `/attendance?classId={id}` |

With `ACADEMIC_MESSAGING_INTERNAL_SECRET` set (shared with messaging
`MESSAGING_INTERNAL_SECRET`), the notifier also sends `X-Internal-Secret` +
`X-Org-Id`/`X-School-Id` so student/parent-originated events pass messaging's
service auth path; otherwise it forwards the caller token like CBT does.
Guardian recipients resolve student→guardian links via platform
`GET /students/{id}/guardians` + `GET /parents/{id}` (`ListGuardianUserIDs`),
deduped with the student user before fan-out.

## Layout

```text
apps/academic/
├── api/proto/academic/v1/academic.proto   # source of truth for messages + services
├── gen/academic/v1/academic.pb.go         # generated protobuf Go types (committed)
├── cmd/academic/main.go                   # Kratos app wiring (HTTP + gRPC)
├── configs/config.yaml                    # config defaults (env overrides)
├── internal/
│   ├── conf/                              # YAML + ACADEMIC_* env loader
│   ├── feature/
│   │   ├── academics/                     # biz / data (memory + postgres) / service
│   │   ├── assessments/
│   │   ├── assignments/
│   │   └── attendance/                    # biz (QR/geo/rules/usecase) / data / service
│   ├── integration/                       # platform HTTP client, thresholds, storage, PDF
│   ├── server/                            # Kratos HTTP/gRPC servers + auth filter/interceptor
│   └── shared/                            # apperr, authctx, grpcx, httpx, memdb,
│                                          # pagination, pgxerr, protoconv, rbac, repoerr,
│                                          # scope, validate
├── migrations/0001_init.sql               # 15 one-syllable tables, cascades, indexes, checks
├── migrations/0002_attendance.sql         # attendance tables + roster + class geofence cols
├── migrations/0003_excuse.sql             # izin/sakit excuse requests
├── scripts/seed_dev.sql                   # dev-only fixtures
├── tests/
│   ├── testutil/                          # JWT signing, contexts, configurable fake platform
│   ├── unit/                              # auth, rbac, config, integration, usecases
│   ├── feature/                           # real Kratos HTTP + gRPC servers over memory stack
│   └── e2e/                               # real Postgres end-to-end (build tag e2e)
├── Makefile
├── Dockerfile
├── docker-entrypoint.sh
└── docker-compose.yml                     # academic + academic-postgres (:5439) + dopbase
```

## API

Base path: `/api/v1`. Every route below requires:

```http
Authorization: Bearer <access-token>
```

The token is an HS256 JWT verified with `ACADEMIC_JWT_SECRET` (shared with the
platform/auth services), `ACADEMIC_JWT_ISSUER`, optional
`ACADEMIC_JWT_AUDIENCE`, and `ACADEMIC_JWT_LEEWAY`. `typ` must be empty or
`access`; `sub` must be a UUID. The JWT `org`/`org_id`/`organization_id`,
`roles`/`role`, and `schools`/`accessible_schools`/`school_ids` claims drive
tenant, RBAC, and school scope. `GET /healthz` is public.

HTTP bodies and responses use **protojson with `UseProtoNames`** (snake_case),
and enums use protobuf enum names. Unknown JSON fields are rejected.

| Resource | HTTP | gRPC service |
|---|---|---|
| Academics | `/academic/context`, `POST/GET /curricula`, `POST/GET /academic-years`, `POST /academic-years/period`, `PUT /academic-years/{id}/period`, `POST /academic-years/{id}/activate`, `POST/GET /semesters`, `POST/GET /subjects`, `PUT /subjects/{id}`, `POST/GET /classes`, `GET/PUT/DELETE /classes/{id}`, `POST /classes/copy`, `POST /classes/{class_id}/subjects`, `PUT/DELETE /classes/{class_id}/subjects/{subject_id}`, `POST/GET /timetable-slots`, `DELETE /timetable-slots/{id}` | `edulink.academic.v1.AcademicsService` |
| Assessments | `POST/GET /assessments`, `POST /assessments/{assessment_id}/remedial`, `POST/GET /assessments/{assessment_id}/grades`, `PUT /assessments/{assessment_id}/grades/{student_id}`, `GET /report-cards`, `POST /report-cards/generate`, `POST /report-cards/{report_card_id}/publish`, `POST /report-cards/{report_card_id}/pdf`, `GET /students/{student_id}/analytics`, `GET /schools/{school_id}/export` | `edulink.academic.v1.AssessmentsService` |
| Assignments | `POST/GET /assignments`, `GET /students/{student_id}/assignments`, `GET /assignments/{assignment_id}/submissions`, `GET /my-submissions`, `POST /assignments/{assignment_id}/submit`, `PUT /submissions/{submission_id}/grade`, `POST/GET /materials`, `DELETE /materials/{material_id}`, `POST/GET /learning-videos`, `GET/PUT/DELETE /learning-videos/{id}` | `edulink.academic.v1.AssignmentsService` |
| Attendance | `PUT/GET /attendance/classes/{class_id}/roster`, `PUT /attendance/classes/{class_id}/geofence`, `GET/POST /attendance/sessions`, `GET /attendance/sessions/{id}`, `POST /attendance/sessions/{id}/start-checkin`, `GET /attendance/sessions/{id}/qr-token`, `GET /attendance/sessions/{id}/records`, `POST /attendance/sessions/{id}/records`, `POST /attendance/sessions/{id}/submit`, `GET /attendance/sessions/{id}/live`, `POST /attendance/sessions/{id}/checkin`, `GET /attendance/sessions/{id}/checkin-info`, `GET /attendance/recap`, `POST /attendance/sync`, `GET /attendance/records/{id}/history`, `POST /attendance/uploads`, `POST /attendance/records/{id}/attachments`, `DELETE /attendance/attachments/{id}`, `GET /attendance/students/{student_id}`, `GET /attendance/students/{student_id}/sessions/{session_id}`, `POST /attendance/sessions/{id}/excuse`, `GET /attendance/classes/{id}/excuses`, `POST /attendance/excuses/{id}/decide` | HTTP/JSON |

Attendance endpoints return JSON (not protojson) with snake_case fields. QR
check-in uses the dynamic token returned by the teacher endpoint; check-in
verifies token bucket/expiry and optional geofence on the server. Error codes
include `SESSION_CLOSED`, `CHECKIN_NOT_ACTIVE`, `QR_INVALID`, `QR_EXPIRED`,
`REASON_REQUIRED`, `LOCATION_REQUIRED`, `LOCATION_INACCURATE`,
`OUTSIDE_GEOFENCE`. The roster read-model endpoint (`PUT .../roster`) is the
sync hook used because this service does not own enrollment.

gRPC clients call `/<package>.<Service>/<Method>`, for example
`/edulink.academic.v1.AcademicsService/AcademicContext`, with the same
`authorization: Bearer <token>` metadata. Application errors map to stable
gRPC codes (`InvalidArgument`, `Unauthenticated`, `PermissionDenied`,
`NotFound`, `AlreadyExists`, `FailedPrecondition`, `Internal`).

### Protobuf contract

`api/proto/academic/v1/academic.proto` defines all messages and the three
services. Regenerate Go types after editing the contract:

```bash
cd apps/academic
protoc -I api/proto \
  --go_out=gen --go_opt=paths=source_relative \
  api/proto/academic/v1/academic.proto
```

## Configuration

`configs/config.yaml` holds dev defaults; environment variables override them:

| Env | Default | Notes |
|---|---|---|
| `ACADEMIC_CONFIG_PATH` | `configs/config.yaml` | YAML path |
| `ACADEMIC_HTTP_ADDR` | `:8105` | HTTP listen address |
| `ACADEMIC_GRPC_ADDR` | `:9105` | gRPC listen address |
| `ACADEMIC_HTTP_TIMEOUT` | `15s` | request timeout |
| `ACADEMIC_DB_STORE` | `memory` | `postgres` in compose/prod; `memory` is dev/test only |
| `ACADEMIC_DATABASE_URL` | — | required when `store=postgres` |
| `ACADEMIC_JWT_SECRET` | dev fallback | store in DopBase `academic/development` |
| `ACADEMIC_JWT_ISSUER` | `edulink` | JWT `iss` check |
| `ACADEMIC_JWT_AUDIENCE` | empty | optional JWT `aud` check |
| `ACADEMIC_JWT_LEEWAY` | `0s` | clock-skew allowance |
| `ACADEMIC_PLATFORM_URL` | empty | platform service base URL; empty disables calls |
| `ACADEMIC_PLATFORM_TIMEOUT` | `3s` | platform HTTP timeout |
| `ACADEMIC_MESSAGING_URL` | empty | messaging base URL for academic events; empty disables (noop) |
| `ACADEMIC_MESSAGING_TIMEOUT` | `3s` | messaging HTTP timeout |
| `ACADEMIC_MESSAGING_INTERNAL_SECRET` | empty | shared with messaging `MESSAGING_INTERNAL_SECRET` (DopBase); enables student/parent-originated events |
| `ACADEMIC_DEFAULT_SCHOOL_ID` | demo UUID | fallback school identity |
| `ACADEMIC_DEFAULT_SCHOOL_NAME` | `Sekolah Demo` | fallback school name |
| `ACADEMIC_TIMEZONE` | `Asia/Jakarta` | local date/time timezone |
| `ACADEMIC_SUBDOMAIN` | `demo` | tenant subdomain for media URLs |
| `ACADEMIC_PUBLIC_BASE_URL` | `http://localhost:8105` | media/public base URL |
| `ACADEMIC_FRONTEND_URL` | `http://localhost:4321` | frontend base URL |
| `ACADEMIC_STORAGE_DRIVER` | `memory` | `memory` or `fs` |
| `ACADEMIC_STORAGE_DIR` | empty | required for `fs` storage |
| `ACADEMIC_DEFAULT_PASSING_GRADE` | 70 | default KKM |
| `ACADEMIC_COMPLETENESS_MIN` | 0.5 | report completeness threshold |
| `ACADEMIC_MAX_REMEDIAL_PER_SUBJECT` | 2 | remedial quota per subject/class |
| `ACADEMIC_MATERIAL_MAX_UPLOAD_MB` | 25 | material attachment size limit |

Additional thresholds live in `configs/config.yaml` under `academic` (class
capacity, weekly hours, passing-grade and weekday bounds, teacher load warning,
period length, auto-year count, max grades per batch, report-card weights, video
segment expectation). They are never hardcoded in usecases.
`internal/integration/thresholds.go` merges platform settings (when available)
with the config values as fallback. Attendance resolves `attendance.*` settings
from platform (`attendance.checkin_enabled`, `attendance.qr_rotation_seconds`,
`attendance.qr_ttl_grace_buckets`, `attendance.checkin_window_minutes`,
`attendance.late_after_minutes`, `attendance.geofence_*`,
`attendance.allow_empty_submit`) with config fallback and reads school/class
geofence from platform `GET /api/v1/school-settings/geofence/{school_id}` when
class override is empty.

## Integrations

- **Platform (`ACADEMIC_PLATFORM_URL`)** — optional HTTP client forwarding the
  caller's Bearer token. Resolves user/student names, validates teacher roles,
  reads platform settings + school geofence, and lists guardian children when
  exposed. When the
  URL is empty or the platform is unreachable, calls return unavailable and
  academic features use config fallbacks (student name `"Siswa"`, no teacher
  role enforcement, configured thresholds).
- **Messaging (`ACADEMIC_MESSAGING_URL`)** — `internal/integration/notifier.go`
  forwards academic events (see RBAC/events section) to messaging
  `POST /api/v1/notifications`, best-effort. With
  `ACADEMIC_MESSAGING_INTERNAL_SECRET` set it also sends the internal-secret
  headers messaging accepts for service-to-service creation.
- **Storage** — `internal/integration/storage.go` supports `memory` and `fs`
  drivers for material attachments and report-card PDFs. Material attachment
  keys must match `materials/<32-hex>.<ext>` and exist in storage; deleting a
  material removes its attachments. Report PDFs are written to
  `reports/{id}.pdf` with a small in-process renderer.
- **Media URLs** — learning-video serialization derives stream URLs from
  `ACADEMIC_PUBLIC_BASE_URL` and `ACADEMIC_SUBDOMAIN`. HLS playlists are
  exposed only when ready; MP4, thumbnail, embed, and watch URLs follow stored
  keys.
- **Database** — PostgreSQL via `pgx` pool. No RLS tables are managed here;
  tenant isolation is enforced by `org_id` on every table and scoped queries.

## Database

PostgreSQL database `edulink_academic` with one-syllable tables:

| Table | Purpose |
|---|---|
| `curr` | global curriculum catalog (no `org_id`) |
| `year` | academic years and period dates |
| `term` | semesters |
| `subj` | subjects |
| `cls` | classes |
| `teach` | class-subject teaching assignments |
| `slot` | timetable slots |
| `exam` | assessments |
| `grade` | student grades and remedial records |
| `card` | report cards |
| `task` | assignments |
| `work` | assignment submissions |
| `mat` | class materials |
| `file` | material attachments |
| `vid` | learning-video metadata |
| `ses` | attendance sessions (status, check-in window/mode/QR secret, geofence snapshot, schedule/period bounds) |
| `att` | attendance records (status, note, source, arrived_at, editor/timestamps) |
| `chk` | student QR/push check-ins (method, status, geo_ok, distance/accuracy) |
| `afile` | attendance evidence attachments (soft delete) |
| `ahist` | attendance change history (`changes`/`meta` JSONB incl. edit reason) |
| `sync` | offline attendance sync logs (unique idempotency key, counts) |
| `roll` | class roster read-model (student/name/NIS/user) for attendance |
| `exc` | izin/sakit excuse requests (pending/approved/rejected) |

Foreign keys cascade on class/subject/assignment deletion so removing a class
removes its teaching, timetable, assessment, grade, assignment, material, and
video rows. Apply the schema:

```bash
# Compose mounts migrations/0001_init.sql + 0002_attendance.sql + 0003_excuse.sql into academic-postgres on a fresh volume
COMPOSE_PROFILES=academic docker compose up -d academic-postgres academic

# Or apply manually to an existing database
psql "postgres://academic:academic@127.0.0.1:5439/edulink_academic?sslmode=disable" \
  -f apps/academic/migrations/0001_init.sql \
  -f apps/academic/migrations/0002_attendance.sql \
  -f apps/academic/migrations/0003_excuse.sql
```

## Running

```bash
# Local binary (memory store, no platform calls)
cd apps/academic
go run ./cmd/academic

# Compose: academic + academic-postgres (:5439) + dopbase
COMPOSE_PROFILES=academic docker compose up -d academic-postgres academic
```

Compose starts the service with the Postgres store, mounts the migration and
dev seed on a fresh volume (`edulink-academic-postgres`, host port `5439`),
and points `ACADEMIC_PLATFORM_URL` at the platform service when available.

## Testing

Test Pyramid layout:

```bash
cd apps/academic

# Unit tests (config, authctx, rbac, integration, usecases, memory repositories)
go test -count=1 ./tests/unit/...

# Feature tests (real Kratos HTTP + gRPC servers over memory stack)
go test -count=1 ./tests/feature/...

# E2E tests (real Postgres; migration applied automatically)
ACADEMIC_E2E_DATABASE_URL="postgres://academic:academic@127.0.0.1:5439/edulink_academic?sslmode=disable" \
  go test -tags integration -count=1 -v ./tests/integration
```

From the repository root:

```bash
pnpm test:academic          # unit + feature
pnpm test:academic:unit
pnpm test:academic:feature
pnpm test:academic:e2e      # requires Postgres on :5439 (or ACADEMIC_E2E_DATABASE_URL)
```

Makefile equivalents: `make test`, `make test-unit`, `make test-feature`,
`make test-e2e`, and `make test-report{,-unit,-feature,-e2e}` for ReportPortal.

E2E tests are tagged `//go:build e2e` and read `ACADEMIC_E2E_DATABASE_URL`
(default `postgres://academic:academic@127.0.0.1:5439/edulink_academic?sslmode=disable`).
They truncate all academic + attendance tables before each test and verify HTTP +
gRPC flows, attendance QR/check-in/live/recap/sync/attachments, storage cleanup,
DB persistence, and cascade deletes.
