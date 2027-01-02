# EduLink Backend Apps

Target backend services for the microservice migration:

**6 domain services** (the public REST/GraphQL/WebSocket gateway is
[`infra/pingap`](../infra/pingap), not an app deployable).

See [`catalog.yaml`](./catalog.yaml) for the machine-readable catalog and
[`../backend/MICROSERVICE_MIGRATION.md`](../backend/MICROSERVICE_MIGRATION.md) for the migration plan.

```text
apps/
├── auth/                   # Auth service — Go Kratos + Ory Hydra SSO (login/logout/refresh)
├── access/                 # S1A Access — Rust + Rocket RBAC (roles seeder, assignments, permission checks)
├── identity_core/          # S1 Identity & Core
├── academic/               # S2 Academic — Go Kratos + PostgreSQL (no enrollment)
├── attendance_cbt/         # S3 Attendance & CBT
├── communication/          # S5 Communication — Rust + Rocket + MongoDB chat
├── messaging/              # Notifications + announcements — Go Kratos + PostgreSQL
├── finance/                # Billing, payments, gateway — Spring Boot + PostgreSQL
├── cbt/                    # Exams, attempts, proctoring — Flask + PostgreSQL
├── media/                  # Uploads (avatar/logo/chat/attendance/material), STT, video HLS — Flask + PostgreSQL + MinIO
├── asset/                  # Media asset service (Rust + Rocket) — storage, lookup by code, compression
└── platform/               # S6 Platform — identity/users + school settings + S4 School Admin (People + Operations; finance in apps/finance)
```

`apps/asset/` is the standalone media asset service (Rust + Rocket) that
extracts uploads, object storage, and media compression from S5. See
[`asset/README.md`](./asset/README.md).

> `apps/auth` is the implemented Go Kratos auth slice: credential login,
> refresh token, and logout through Ory Hydra, with its own PostgreSQL database
> (`edulink_auth`) and DopBase secret integration.
>
> `apps/access` is the Rust + Rocket RBAC service (`edulink_access` database):
> it seeds the default roles (`student`, `teacher`, `parent`, `owner`), manages
> per-foundation user-role assignments, and answers permission checks. It
> verifies bearer tokens issued by `apps/auth` (Hydra OAuth2 introspection)
> and the legacy shared HS256 JWT. See [`access/README.md`](./access/README.md).

Existing code stays in `backend/app/` until each domain is extracted. Do not
duplicate implementations in both locations.

## Boundaries and Data Owners

| ID | Service | Owns | Does not own |
|---|---|---|---|
| S1 | Identity & Core | Auth, sessions, users, RBAC, organizations, schools, settings, config, audit | Academic, attendance, billing, chat, media processing |
| S1A | Access | Role catalog and default role seeder (`student`, `teacher`, `parent`, `owner`), foundation user-role assignments, permission checks (`apps/access`) | Auth credentials/sessions, user master data, academic data |
| S2 | Academic | Academic periods, classes, subjects, teaching loads, timetable, assessments, grades, report cards, assignments, attendance (sessions/records/check-ins), learning content metadata (no enrollment) | Credentials, exam attempts, enrollment |
| S3 | Attendance & CBT | CBT exams, attempts, answers, proctoring (`apps/cbt`); attendance moved to `apps/academic` | Student master data, grades, media storage |
| S4 | School Admin (merged) | People + Operations merged into `apps/platform` (S6); finance/bills/payments remain in `apps/finance` | Auth/session tables, academic grading, chat/notifications |
| S5 | Communication | Direct and group chat rooms, messages, attachment metadata, read state | User/student master data, auth, billing, exam answers, media binary storage |
| S5A | Media | Upload storage (avatar/logo/chat/attendance/material), speech transcription/attendance voice parse, video transcoding/HLS streaming | User/student/class master data, billing, chat rooms, learning metadata ownership (academic) |
| S6 | Platform | Platform admin auth, `/admin/graphql`, tenant catalog, provisioning, billing gates, platform audit, plus merged School Admin People (students, guardians, teachers, activation codes, imports) and Operations (PPDB, staff attendance, leaves, extracurriculars, tasks) in `apps/platform` | Tenant business tables except through contracts; finance owned by `apps/finance` |
| G0 | API Gateway (`infra/pingap`) | Public REST, GraphQL and WebSocket routing, upstream health checks, auth/tenant header forwarding | Business data |

## Data Ownership Rules

1. Every table has exactly one owning service.
2. No service writes directly to another service's tables.
3. Cross-service reads use internal APIs, events, or explicitly owned read models.
4. Cross-service references use immutable UUIDs, not cross-database foreign keys.
5. Tenant data services enforce RLS; the gateway never bypasses tenant context.
6. Platform data (`edulink_platform`) is owned by S6 and isolated from tenant data.
7. Shared libraries contain contracts and helpers only, never business data access.

## Shared Contracts

| Contract | Owner | Consumers |
|---|---|---|
| Auth verification, sessions | S1 | Gateway, S2-S6 |
| RBAC role catalog, user-role assignments, permission checks | S1A Access | Gateway, S2-S6 |
| Tenant resolution and catalog | S6 | Gateway, S1-S5 |
| User, school, and config lookup | S1 | S2-S6 |
| Student, guardian, teacher lookup | S6 Platform | S2, S3, S5 |
| Class lookup | S2 | S3, S5 |
| School admin people/operations (students, staff, PPDB, tasks) | S6 Platform | S2, S3, S5 |
| Audit event ingestion | S1 | S2-S6 |
| Chat delivery (future hooks) | S5 | S2, S3, S4 |
| Object storage and media processing | S5A Asset | S2, S4 |

## Extraction Order

1. Phase 0: discovery and boundary confirmation
2. Phase 1: shared library and service template
3. Phase 2: GraphQL Gateway
4. Phase 3: data separation readiness
5. S1 Identity & Core
6. S4 School Admin (People first, then Finance/Operations)
7. S2 Academic
8. S3 Attendance & CBT
9. S5 Communication
10. S6 Platform
11. Cutover, cleanup, decommission monolith

## Service Stack Options

Each service may use one of the following stacks. Pick one stack per service,
record it in that service's `README.md`, and keep the service structure
feature-driven.

| Language | Framework | Structure convention |
|---|---|---|
| Go | Kratos (`go-kratos/kratos`) | Follow the generated Kratos layout (`cmd/`, `api/`, `configs/`, `internal/{biz,data,service,server}/`, `third_party/`). Group each feature inside the generated layers under its feature name. |
| Python | FastAPI + Strawberry (same stack as current backend) | Follow the existing feature-driven backend layout: `app/features/<feature>/{api,services,infrastructure}` plus `app/shared/` for the kernel. |
| Rust | Rocket (`rocket.rs`) | Follow the Rocket starter layout (`Cargo.toml`, `src/main.rs`, `src/routes.rs`, etc.) and group feature modules under `src/features/<feature>/`. |
| Java | Spring Boot | Follow the generated Maven/Gradle layout and group feature packages under `src/main/java/<base_package>/<feature>/` with `controller`, `service`, `repository`, `entity`, and `dto` packages inside each feature. |

## Feature-Driven Folder Rules

1. If the framework or its generator provides a standard folder structure, follow
   that structure first. Do not fight the framework scaffold.
2. Organize business code by feature or domain, not by technical layer at the
   top level. A feature owns its API, application logic, and persistence code.
3. Technical layers such as `api/`, `service/`, or `repository/` exist inside a
   feature, or where the framework requires a global layer.
4. Shared code belongs in an explicit shared/kernel module. Do not create a
   generic `utils/` dumping ground.
5. Every service must keep its `README.md` updated with its chosen stack,
   feature list, owned data, and external contracts.
6. A service must not import source code from another service. Cross-service
   communication uses contracts, HTTP, or events only.
