# EduLink

**Multi-tenant school management SaaS for Indonesian schools (SD/SMP/SMA/SMK)** — one codebase for the foundation/school admin panel, the teacher app, the student & parent app, and the platform super-admin portal.

The UI defaults to Bahasa Indonesia (Indonesian first), with an English toggle. Tenant data is isolated per organization (PostgreSQL + Row Level Security), and authorization is enforced in the API against a single-source RBAC permission matrix.

## Application Surfaces

| App | Path | Dev port | Audience |
| --- | --- | --- | --- |
| Admin panel | `frontend/client` | 4321 | Foundation owner, school admin, principal, finance, staff |
| Teacher app (PWA) | `frontend/app/teacher` | 4323 | Teachers |
| Education app (PWA) | `frontend/app/education` | 4324 | Students & parents |
| Platform portal | `portal` (Laravel + Filament) | 4322 | EduLink super-admins |

Modules are scoped by RBAC: teachers cannot enter the admin panel (they are redirected to their own app), students/parents only see their own (or their linked children's) data, and the admin sidebar menu follows the logged-in user's permissions.

## Key Features

- **Academics** — master data (curricula, academic years, classes, subjects, timetables), students & guardians (code-based self activation), teachers, enrollments, Excel import.
- **Attendance** — manual entry, dynamic QR, geofencing, voice check-in, student push check-in, recaps, offline-first sync.
- **Assessment** — per-assignment grade entry (formative/summative), passing grades and weights from the config engine (nothing hardcoded), remedial, published report cards.
- **Assignments & materials** — teachers create assignments and upload materials/videos; students view and submit from their app; parents monitor per child.
- **Learning videos (YouTube-style)** — upload to MinIO → segmented multi-resolution HLS transcoding (360/720/1080p, 6-second segments) → adaptive streaming + embed.
- **Online exams (CBT) + browser proctoring** — MCQ question bank, server-side timer, autosave, violation detection (tab switch, blur, fullscreen exit, copy/paste) with auto-submit at the limit, realtime teacher monitoring.
- **Communication** — class chats per audience (Students / Parents, read-only admin monitoring), announcements per audience, in-app notifications & push.
- **Finance** — scheduled mass billing (mid-month proration), cashier payments & verification, Midtrans Snap payment links, automated dunning & suspension via the portal.
- **HR** — staff attendance, teacher leave requests with admin/principal approval, staff tasks.
- **Observability** — structured logs (structlog JSON → OTLP → OpenObserve), OpenTelemetry traces/metrics, PII-free product events.

## Stack

| Layer | Choice |
| --- | --- |
| Admin panel | Astro 7 (SSR) + Svelte 5 (runes) + Tailwind CSS v4, `@edulink/ui` design system (Atomic Design) |
| Mobile PWAs | Vite + Svelte 5 + Framework7, shared `@edulink/mobile-core` |
| Portal | Laravel + Filament (connects directly to the platform database) |
| API | FastAPI + Strawberry GraphQL (tenant & admin/platform endpoints, per-tenant RLS) |
| Database | PostgreSQL (multi-tenant RLS) — two logical clusters: tenant & platform |
| Cache/queue | Redis |
| Storage | S3-compatible (local MinIO / S3 / R2) |
| i18n | Per-app JSON dictionaries (`src/i18n/{id,en}.json`) seeded into Tolgee |
| Monorepo | pnpm workspaces |

## Repository Layout

```
frontend/client/            Astro SSR — school admin panel (tenant subdomain)
frontend/app/teacher/       Teacher PWA
frontend/app/education/     Student & parent PWA
frontend/packages/ui/       Shared design system (@edulink/ui)
frontend/packages/mobile-core/  Shared mobile PWA core
portal/                     Laravel + Filament — platform super-admin
backend/                    FastAPI + GraphQL (tenant & admin/platform)
apps/auth/                  Go Kratos auth service — Ory Hydra SSO login/logout/refresh
apps/asset/                 Rust + Rocket media asset service — MinIO/S3 storage, lookup by code, compression
infra/                      Toggleable shared infrastructure Compose modules (profiles)
observability/              OpenObserve / OTel Collector configuration
tests/                      Browser E2E — teacher→student→parent→admin relations
```

## Running Locally

Prerequisites: Node 22 + pnpm, Python 3.12, and these services (via EnvKit or Docker):

- PostgreSQL (`edulink_tenant` & `edulink_platform` databases)
- Redis, MinIO (S3), Tolgee (optional, translation management)

```bash
# Backend
cd backend
python -m venv ../.venv && ../.venv/bin/pip install -e ".[dev]"
make db-test   # or run migrations via the Makefile
../.venv/bin/uvicorn app.main:app --port 8101

# Frontend (from repo root)
pnpm install
pnpm dev                # admin panel → http://localhost:4321
pnpm --filter @edulink/teacher dev    # → http://localhost:4323
pnpm --filter @edulink/education dev  # → http://localhost:4324
pnpm dev:portal         # Laravel portal → http://localhost:4322
```

Verification commands:

```bash
pnpm check                                   # astro check for the admin panel
pnpm --filter @edulink/ui check              # svelte-check for the design system
pnpm build                                   # build all apps (must pass)
node --test tests/unit/*.test.mjs            # frontend guard tests
cd backend && ../.venv/bin/python -m pytest -q
```

## Demo Accounts

| Tenant | Admin panel | Accounts (password `demo-password`) |
| --- | --- | --- |
| Demo (`demo.sch.id`) | http://localhost:4321 | `owner@demo.sch.id`, `admin@demo.sch.id`, `guru@demo.sch.id`, `siswa@demo.sch.id`, `ortu@demo.sch.id` |
| Yadika (`yadika.sch.id`) | http://yadika.localhost:4321 | `owner@yadika.sch.id`, `guru@yadika.sch.id`, `siswa@yadika.sch.id`, `ortu@yadika.sch.id` |

## Key Conventions

- **No business rules in code** — thresholds (passing grades, limits, weights, day counts) come from the config engine; components only display resolved values.
- **No hardcoded design values** — tokens from the design system only.
- **Svelte 5 runes only** for interactive UI; `.astro` files must not use `{#if}`/`{#each}` directives (toolchain limitation — use expressions).
- Architecture, business rules, and the RBAC matrix are summarized in `AGENTS.md` — read it before changing product behavior.
