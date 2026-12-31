# Backend Microservice Migration Plan

## Goal

Split the current single FastAPI backend into **6 domain services + 1 GraphQL Gateway = 7 deployable services**, while keeping the existing GraphQL contract, tenant isolation, RLS, and frontend behavior unchanged.

This is a strangler migration: each domain is extracted behind the gateway, verified, and cut over independently. No big-bang rewrite.

## Current State

Today one deployable (`backend/`) contains:

- Tenant GraphQL endpoint `/graphql`
- Platform GraphQL endpoint `/admin/graphql`
- REST uploads, media streaming, chat WebSocket, payment webhook, speech and telemetry endpoints
- 12 feature modules under `app/features/`
- Tenant and platform databases in one process
- Shared auth, RLS context, config engine, storage, mailer, push, and media processing

## Target Services

| ID | Service | Responsibilities | Current source modules | Primary data ownership |
|---|---|---|---|---|
| S1 | **Identity & Core** | Authentication, sessions, RBAC, users, organizations, schools, school settings, config engine, audit, tenant catalog | `features/identity_access`, `features/organizations`, `features/school_settings`, `domains/tenant/services/{auth,roles,scope,onboarding,audit}`, `services/config*` | users, roles, sessions, organizations, schools, settings, config overrides, audit logs |
| S2 | **Academic** | Academic years, semesters, curricula, classes, subjects, enrollments, timetable, assessments, grades, report cards, assignments, materials | `features/academics`, `features/assessments`, `features/assignments`, `domains/tenant/services/academics.py` | academic master data, assessments, grades, assignments, materials metadata |
| S3 | **Attendance & CBT** | Attendance sessions and records, QR/geofence/voice attendance, exams, attempts, answers, proctoring events | `features/attendance`, `features/cbt`, `domains/tenant/services/{attendance_qr,attendance_voice,geo,cbt}.py` | attendance tables, exams, questions, attempts, answers, proctor events |
| S4 | **School Admin** | Students, guardians, teachers, activation codes, PPDB, staff attendance/leaves, extracurriculars, tasks, finance, bills, payments, payment webhooks | `features/people`, `features/operations`, `features/finance`, `domains/tenant/services/{finance,import_engine}.py`, payment webhook in `main.py` | students, guardians, teachers, enrollment links, operations data, bills, payments, payment settings |
| S5 | **Communication & Media** | Notifications, announcements, class chat, push, uploads, storage, media streaming, video processing, speech, PDF reports | `features/communications`, `services/{chat_broker,push,storage,video_processing,speech,report_pdf}`, `api/media.py`, upload endpoints in `main.py` | notifications, announcements, chat rooms/messages, push subscriptions, media metadata, object storage keys |
| S6 | **Platform** | Superadmin auth, `/admin/graphql`, tenant provisioning, platform billing gates, platform audit and support operations | `api/graphql/platform.py`, `domains/platform/`, `migrations/platform/` | `edulink_platform` database |
| G0 | **GraphQL Gateway** | Public `/graphql` and `/admin/graphql`, schema composition, auth forwarding, tenant context, rate limits, tracing | New service | No business data |

Keep a shared library (not a service) for JWT/Hydra verification, RBAC guards, tenant context, RLS helpers, error format, structured logging, telemetry, and service-to-service auth.

## Key Rules

1. Preserve existing GraphQL schema and frontend queries during migration.
2. Every service owns its tables. No direct cross-service database writes.
3. Cross-service reads use internal APIs or explicitly owned read models.
4. Tenant identity is always derived from validated token/host/context, never from free-form client input.
5. RLS remains enforced in every tenant data service.
6. Platform data remains isolated from tenant data.
7. Background work (video, speech, PDF, notifications, retention) runs outside request critical paths.
8. Rollback must be possible per domain through gateway routing and feature flags.

## Execution Order

### Phase 0 — Discovery and boundaries

- [ ] Inventory every resolver, REST route, WebSocket, webhook, background job, and migration.
- [ ] Map tables to service ownership and list cross-service data requirements.
- [ ] Confirm the 6 domain boundaries and publish the service catalog.
- [ ] Document API contracts and ownership for shared entities such as students, classes, users, and permissions.
- [ ] Create ADRs for gateway composition, data split, and service-to-service authentication.

### Phase 1 — Shared foundation

- [ ] Extract shared library: errors, GraphQL IDs, logging, telemetry, config client, auth guards, RLS/tenant context.
- [ ] Create a standard FastAPI + Strawberry service template.
- [ ] Add service template Dockerfile, health/ready endpoints, environment config, and local dev commands.
- [ ] Update Docker Compose/Kubernetes and CI for 7 deployables.
- [ ] Add service-level lint, mypy, unit, contract, and build gates.

### Phase 2 — GraphQL Gateway

- [ ] Implement gateway with schema composition (federation or stitching).
- [ ] Keep `/graphql` and `/admin/graphql` as the public entrypoints.
- [ ] Forward authorization, tenant context, request ID, and relevant headers to services.
- [ ] Move query depth, alias, token, rate-limit, and CORS controls to the gateway.
- [ ] Add schema compatibility and contract tests.

### Phase 3 — Data separation readiness

- [ ] Define per-service migration ownership and schema boundaries.
- [ ] Prepare internal APIs or events for cross-service entities.
- [ ] Add RLS and tenant isolation tests for each extracted service.
- [ ] Prepare dual-read and shadow-compare tooling for migration verification.

### Phase 4 — Extract S1 Identity & Core

Do this first because every service depends on auth, tenant context, permissions, and config.

- [ ] Move auth, sessions, users, roles, organizations, schools, settings, config, audit, and onboarding into S1.
- [ ] Move authentication and permission checks to the shared library plus S1 internal endpoints.
- [ ] Route auth and identity GraphQL fields through the gateway to S1.
- [ ] Verify login, refresh, logout, role assignment, RBAC, config resolution, and RLS isolation.
- [ ] Keep the monolith running for all remaining domains.

### Phase 5 — Extract S4 School Admin (People first, then Finance)

People data is needed by Academic and Attendance, so extract the People slice before those services.

- [ ] Move people, students, guardians, teachers, activation codes, PPDB, staff, and operations into S4.
- [ ] Move finance, bills, payments, payment gateway settings, and payment webhook into S4.
- [ ] Expose internal APIs for students, guardians, teachers, and school membership.
- [ ] Route people, operations, and finance GraphQL fields to S4.
- [ ] Verify import flows, activation, billing, payment verification, and webhook idempotency.

### Phase 6 — Extract S2 Academic

- [ ] Move academics, assessments, assignments, materials metadata, and report card flows into S2.
- [ ] Consume student/class/teacher data through S4 and S1 contracts.
- [ ] Route academic GraphQL fields to S2.
- [ ] Verify academic periods, enrollment, timetable, grading, report cards, and assignments.

### Phase 7 — Extract S3 Attendance & CBT

- [ ] Move attendance, QR/geofence/voice attendance, CBT exams, attempts, answers, and proctoring into S3.
- [ ] Move attendance/CBT background and real-time paths out of the monolith request process.
- [ ] Route attendance and CBT GraphQL fields to S3.
- [ ] Verify offline sync, QR/geofence check-in, exam timer, autosave, auto-submit, and proctoring events.

### Phase 8 — Extract S5 Communication & Media

- [ ] Move notifications, announcements, chat, push, and WebSocket broker into S5.
- [ ] Move uploads, storage, media proxy, video processing, speech, and PDF generation into S5.
- [ ] Run heavy media jobs in dedicated workers, not API workers.
- [ ] Route communication GraphQL fields and REST media endpoints to S5.
- [ ] Verify chat delivery, push notifications, upload limits, HLS playback, and report generation.

### Phase 9 — Extract S6 Platform

- [ ] Move `/admin/graphql`, platform auth, provisioning, billing gates, and platform audit into S6.
- [ ] Ensure S6 accesses only `edulink_platform` and calls tenant services through contracts.
- [ ] Route `/admin/graphql` through the gateway to S6.
- [ ] Verify provisioning, tenant activation, suspension, billing, and platform authorization.

### Phase 10 — Cutover and cleanup

- [ ] Route all traffic through the gateway with feature flags per domain.
- [ ] Run shadow/shadow-compare checks before disabling monolith paths.
- [ ] Remove migrated routers, services, and tables access from the monolith.
- [ ] Remove the monolith deployable after all domains are cut over.
- [ ] Update architecture diagrams, runbooks, and incident procedures.
- [ ] Add per-service dashboards, alerts, and SLOs.

## Recommended Order at a Glance

1. Phase 0: discovery and boundaries
2. Phase 1: shared foundation and service template
3. Phase 2: GraphQL Gateway
4. Phase 3: data separation readiness
5. S1 Identity & Core
6. S4 School Admin (People, then Finance/Operations)
7. S2 Academic
8. S3 Attendance & CBT
9. S5 Communication & Media
10. S6 Platform
11. Cutover, cleanup, decommission monolith

## Definition of Done per Service

- Service has its own deployable, health checks, config, and CI pipeline.
- Service owns its tables and has RLS isolation tests.
- GraphQL/REST contract remains compatible through the gateway.
- No direct SQL access to another service's owned tables.
- Auth, tenant context, audit, logging, metrics, and tracing are wired.
- Rollback path and runbook are documented.
