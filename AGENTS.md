# AGENTS.md · EduLink

Multi-tenant School Management SaaS for Indonesian schools (SD/SMP/SMA/SMK).

**Product requirements live in `plans/`.** Read the relevant file before implementing
any feature — the code is not the source of truth for behavior.

| Working on | Read first |
|---|---|
| Platform, tenancy, provisioning, or auth boundary | `.agents/rules/architecture.md` |
| Creating/changing a service | `.agents/rules/coding-style.md` |
| Infrastructure / Docker Compose | `.agents/rules/infra-guide.md` |
| Any frontend code | `.agents/rules/frontend.md` + `.opencode/skill/astro-frontend-rules/SKILL.md` |
| Creating a new app/service folder | `.agents/rules/app-guide.md` |
| Tests / Test Pyramid | `.agents/rules/testing.md` |
| Marking a goal done / committing | `.agents/rules/definition-of-done.md` |
| Browser E2E journeys (POM, Blood Browser, ReportPortal) | `.agents/rules/e2e-pom.md` |
| Test reporting / ReportPortal | `.agents/rules/reportportal-guide.md` |
| Business rules, formulas | `plans/07-business-rules.md` |
| Any hardcoded threshold? | `plans/17-dynamic-configuration.md` |
| Permissions / who can see what | `plans/08-rbac-matrix.md` |
| Feature acceptance criteria | `plans/09-user-stories.md` |
| Offline behavior | `plans/12-offline-sync.md` |
| Privacy, consent, retention | `plans/11-privacy-compliance.md` |
| Data model | `plans/04-data-model.md` |
| Roadmap / what to build now | `plans/06-implementation-plan.md` |

## Engineering guides (English)

Detailed binding guides live in `.agents/` and are written in English:

- [`.agents/README.md`](.agents/README.md) — index of all guides.
- [`.agents/rules/architecture.md`](.agents/rules/architecture.md) — platform onboarding flow
  (Portal registers foundation → subdomain + dedicated database), database-per-foundation
  tenancy, future self-hosted/on-premise direction, and auth ownership boundaries.
- [`.agents/rules/coding-style.md`](.agents/rules/coding-style.md) — Go Kratos best practices,
  feature-driven service structure, APIs, config, errors, data ownership.
- [`.agents/rules/infra-guide.md`](.agents/rules/infra-guide.md) — infra modules, profile
  toggles, service-owned data stores, shared infra includes, secrets.
- [`.agents/rules/frontend.md`](.agents/rules/frontend.md) — Astro/Svelte rules,
  Atomic Design, states, accessibility, GraphQL/BFF, frontend testing.
- [`.agents/rules/app-guide.md`](.agents/rules/app-guide.md) — required layout/files for new
  deployables (`apps/<service>/`), compose, Dockerfile, DopBase, Definition of Done.
- [`.agents/rules/testing.md`](.agents/rules/testing.md) — Test Pyramid structure
  (unit → feature/service → E2E) and layer rules.
- [`.agents/rules/definition-of-done.md`](.agents/rules/definition-of-done.md) — binding
  definition of done: unit + feature + integration tests per touched service, browser E2E,
  verification evidence, and one scoped Conventional Commit after each goal.
- [`.agents/rules/reportportal-guide.md`](.agents/rules/reportportal-guide.md) — self-hosted
  ReportPortal, `RP_*` env contract, runner integration, CI examples.

## Repo layout

```
frontend/client/       Astro 7 SSR — aplikasi sekolah (tenant subdomain), port 4321
portal/       **Laravel + Filament** — aplikasi platform super-admin, port 4322
              → koneksi langsung `edulink_platform` (role `edulink_portal`) via Eloquent
              → akses data tenant hanya lewat `/admin/graphql` (FastAPI)
frontend/packages/ui/  Shared design system (workspace package @edulink/ui) — untuk `frontend/client/`
backend/      FastAPI + Strawberry GraphQL (Fase 1 core selesai)
apps/         Microservices (Go Kratos, Rust Rocket, etc.) — see `apps/README.md`
.agents/       English engineering guides for services, infra, frontend, apps, testing, reporting
infra/        Toggleable shared infrastructure Compose modules
plans/        Dokumentasi produk & engineering — TIDAK di-commit (gitignore)
```

## Stack

| Layer | Choice |
|---|---|
| Framework | Astro 7, `output: 'server'`, `@astrojs/node` standalone (client + portal) |
| UI framework | **Svelte 5** (runes mode) — first and only choice |
| Styling | Tailwind v4 via `@tailwindcss/vite`, tokens in `frontend/packages/ui/src/styles/index.css` |
| API | apps/* microservices via Pingap gateway (backend monolith removed) |
| Database | PostgreSQL with RLS for multi-tenancy |
| Cache/Queue | Redis |
| Monorepo | pnpm workspaces |
| Language | TypeScript (strict), Indonesian for all UI copy |

## Non-negotiable rules

### Frontend
1. **Svelte-first.** Interactive UI → Svelte 5 island. Pure markup → `.astro`.
2. **Zero JS by default.** Cheapest `client:*` directive that works.
3. **Atomic Design is strictly per-folder.**
   `frontend/packages/ui/src/` holds atoms → molecules → layout/charts/icons → organisms → templates.
   Setiap komponen UI WAJIB berada dalam foldernya sendiri (co-location per folder):
   - Contoh Atom: `/atoms/button/{Button.svelte, button.types.ts, button.styles.css, index.ts}`
   - Contoh Molecule: `/molecules/dropdown-panel/{DropdownPanel.svelte, dropdown-panel.types.ts, index.ts}`
   - Contoh Organism: `/organisms/topbar/{Topbar.svelte, topbar.types.ts, index.ts}`
   Setiap folder komponen mengekspor API-nya melalui `index.ts`, dan layer index (`atoms/index.ts`, `molecules/index.ts`, `organisms/index.ts`) mere-ekspor semua komponen agar import clean dan modular.
   Lower layers never import higher layers. Pages live in `frontend/client/src/pages/`.
4. **No hardcoded design values.** Tokens only (`bg-brand-600`, `rounded-md`).
   Brand color from `--tenant-brand`. Tokens live in `frontend/packages/ui/src/styles/index.css`.
5. **Svelte 5 runes only.** `$props()`, `$state()`, `$derived()`, `$effect()`.
   Never `export let`, never `$:`.
6. **No secrets in the browser.** SSR only; tokens stay server-side.
6b. **`.astro` may not use Astro directives.** `{#if}`, `{#each}`, `{#await}`,
   `{#snippet}` all fail `astro build` with Astro 7's `@astrojs/compiler-rs`
   (`Expected 'in' but found 'Identifier'`). Use expressions — `{cond && <…>}`,
   `{cond ? <a/> : <b/>}`, `{rows.map(r => <Row key={r.id} />)}` — and
   `<Fragment slot="…">` for named slots. Push real branching into Svelte
   components. `astro check` does NOT catch this; `astro build` does.

### Product
7. **No business rule in code.** Thresholds (KKM, limits, weights, day counts) come from
   the config layer. Components may only *display* resolved values. Adding a hardcoded
   number is a defect.
8. **Bahasa Indonesia first.** All user-facing strings. Dates `DD/MM/YYYY`, currency `Rp`.
9. **Mobile-first.** Design for 360px. Teachers use cheap Android phones.
10. **Every state handled.** Loading, empty, error. No blank screens.
11. **Accessibility required.** Real elements, labels, keyboard paths.

### Security
12. Tenant identity comes from the server-validated subdomain only — never a
    client-supplied header.
13. Authorization is enforced in the API (RLS + permissions), never in the frontend.
14. No PII in logs, in analytics events, or in error messages.

### Language & collaboration
15. **English for engineering communication.** Assistant responses, code,
    identifiers, comments, test names, branch names, commit messages, PR
    titles/bodies, and technical documentation are written in English.
    Indonesian is reserved for user-facing UI copy and i18n strings (rule 8).
16. **Conventional commits.** Commit and PR titles use
    `<type>(<scope>): <summary>` in English, e.g.
    `feat(attendance): schedule-based attendance workflow`.
17. **PR format.** Every PR body is in English and follows this structure:

    ```markdown
    ## Summary
    - What changed and why.

    ## Changes
    - Key changes grouped by area.

    ## Verification
    - Commands/tests run and their results.

    ## Notes
    - Risks, migrations, follow-ups (optional).
    ```

    Keep the PR title/body updated when follow-up commits change scope, and
    always use the base branch explicitly requested by the user.
18. **Conflict-free PRs.** Before opening a PR, fetch the base branch and
    verify the feature branch merges into it without conflicts (for example
    `gh pr view --json mergeable` after opening, or a local test merge /
    `git merge-tree` check before opening). If a conflict exists, report it
    to the user and do not open the PR yet — fix the conflict on the feature
    branch first (merge or rebase the base branch, resolve, re-run the
    affected tests), then proceed. If a PR is already open and turns
    conflicted because the base branch moved, resolve it on the feature
    branch and push; never force-push or rewrite the base branch.

## Commands

**Do not mark a goal done without the definition of done.** Before declaring
completion, verify and record unit + feature + integration tests for every
service touched, run browser E2E with Blood Browser for user-facing journeys,
and commit the goal with a Conventional Commit message. See
[`.agents/rules/definition-of-done.md`](.agents/rules/definition-of-done.md).

```bash
pnpm dev                                        # client → http://localhost:4321
pnpm dev:portal                                 # portal → http://localhost:4322
pnpm check                                      # astro check for both (must be 0 errors)
pnpm --filter @edulink/ui check                 # svelte-check design system (must be 0 errors)
pnpm build                                      # build both apps — MUST pass
pnpm format                                     # format prettier
```

Per app: `pnpm --filter @edulink/client dev` · `pnpm --filter @edulink/portal dev`

`pnpm build` is not optional — it is the only gate that catches rule 6b (Astro
directives) and module-resolution problems. Run all three before claiming done.

## Agents & skills

| Name | Type | Purpose |
|---|---|---|
| `astro-frontend-rules` | skill | Binding frontend conventions. Load before any frontend work. |
| `astro-frontend-builder` | agent | Writes/edits Astro + Svelte code following those rules |
| `astro-reviewer` | agent | Read-only reviewer for violations and accessibility |

---

Current state

- Monorepo (pnpm workspaces) scaffolded with Astro 7 + Svelte 5 + Tailwind 4.
- `.agents/` — shared design system, green on `svelte-check` (0/0):
  - rules (3): `coding-style.md`, `frontend.md`, `testing.md`
  - skills (1): `astro-frontend-rules/SKILL.md`
  - agents: placeholder for sub-agent definitions
- `frontend/client/` — SSR config, tenant middleware, `src/lib/nav.ts` (role → menu, serializable),
  and a **UI slice** dashboard admin di `src/pages/index.astro` memakai data mock
  `src/lib/mock/dashboard.ts`. Mock akan dihapus saat backend siap.
- `portal/` — SSR config, own tokens, template `PortalShell`. Smoke page only.
- Verified: `pnpm check` 0 errors, `pnpm --filter @edulink/ui check` 0/0,
  `pnpm build` sukses kedua app, SSR 200 di dev.
- **Backend Fase 0 jadi (2026-10-30).** `backend/` FastAPI: 2 endpoint GraphQL (`/graphql`
  tenant, `/admin/graphql` platform), 2 database (`edulink_tenant` + `edulink_platform`),
  core models + RLS aktif (organizations/schools/users/user_roles), RBAC matrix engine
  `(app/core/permissions.py` + `rbac.py`, invariant delegasi D1–D6), config engine
  (`services/config.py` + 20 key registry + plans seed), seed demo, 28 test unit hijau +
  3 isolasi RLS level-DB. DEV memakai layanan **EnvKit** (postgres :5432 · redis :6379
  · mailpit :8025; tanpa docker images — compose file kept untuk dockerization).
  Jalankan: `make docker-up` (backend monolith removed; services from `apps/`).
  Next per `plans/06` Fase 1 lanjutan: wizard onboarding, admin schema CRUD,
  activation codes siswa/ortu, `own_subject` narrowing.
- **Fase 1 core jadi (2026-10-30).** JWT auth — access 15m HS256 (sub+org),
  refresh rotate + **deteksi reuse → revoke semua session**, argon2 login;
  migration `user_sessions` + `audit_logs`; context builder `compute_access()`
  (union role → `accessible_school_ids`) + RLS-pin per request via `pinned_session`
  (set_config); guards `require_permission`; GraphQL tenant: `authLogin /
  authRefresh / authLogout`, `me`, `schools` (guarded `school.read`);
  e2e auth-flow test hijau (login→guard→rotate→reuse→logout). Total test:
  32 passed (DB) / 28 unit. Struktur baru: `app/domains/tenant/services/{auth,scope}.py`,
  `app/api/graphql/{guards,tenant}.py`.
- **Fase 2 core jadi (2026-11-02, commits `6e457e5`+`195e312`).** Migration
  `0005_data_master` (curricula, grade_levels, majors, academic_years/semesters,
  classes/subjects/class_subjects, enrollments, students+current_school_id,
  guardians/student_guardians, teachers, activation_codes — RLS org & school
  scope); GraphQL `students` query (scope org/school), `createStudent`,
  `createEnrollment`, `createGuardian`, **`issueActivationCode` + `activateCode`**
  (self-service, kode `EDU+token`, parent=org-wide role school NULL — tenant
  migration `0006` melonggarkan CHECK), `createClassSubject` (upsert + teacher
  role check school sama); permissions org owner/admin += enrollment/teacher/
  subject/class.manage; `auth.login` InvalidHashError → BAD_CREDENTIALS.
  **51 test pass** (28 unit + 23 DB e2e).
  Sisa Fase 2: guardian list/detail, import Excel (Arq), timetableSlots,
  config layer untuk passing_grade di class_subjects (config engine), UI.
- **Fase 2 narrowing jadi (2026-11-02, commit `4105aff`).** `Access.students_scope()`:
  row-level scope `students` sesuai `08` §8.4/§8.5 — teacher → siswa kelas diajar
  (class_subjects) ATAU wali (homeroom_teacher_id); student → self; parent → anak
  via `student_guardians`; org-level/school-staff → all (RLS snapshot menahan);
  tanpa role cocok → `false` (deny). GraphQL `students` query memakai scope ini.
  55 test pass.
  Sisa Fase 2: guardian list/detail, import Excel (Arq), timetableSlots, UI.
- **Fase 2 wrap-up + client wiring (2026-11-03, commit `d250575`).**
  Backend: `guardians`/`teachers` list query (user.read; teacher/parent denied
  karena own-scope — matrix 08 §8.5); Client Astro: `lib/gql/server.ts` (server
  fetch + cookies httpOnly), `/api/auth/{login,logout}` (form POST zero-JS),
  `/auth/masuk` (Indonesian error map), `/profil` (me + schools + students
  scoped oleh students narrowing). Tenant dev bypass slug `demo` (catalog).
  Validasi: login `owner@yadika` 303 → `/profil` 200 — pnpm build client OK.
- **Provisioning PC-0/PC-1 jadi (2026-10-31, commit `558d0fe`).** Katalog
  `tenants` + jurnal `tenant_provisioning_jobs` (platform migration `0003`);
  template DB `edulink_tenant_template` (`make template`; schema-clean clone);
  Portal Laravel: `TenantProvisioner` 7-step idempotent + job `ProvisionTenant`
  + Filament resource Tenants + `tenants:provision` CLI. **Tenant nyata
  pertama `yadika` = ACTIVE** (`edulink_org_yadika`, owner login-ready saat
  TenantResolver jadi). Tenant migration `0004` = RLS helper `app_setting_uuid()`/
  `app_accessible_schools()` — missing/'' kontex → deny-by-default 0 row (bukan error).
  Sisa: PC-2 UI polish · PC-4 DNS dev · PC-5 billing gates + fan-out.
- **PC-5 jadi (2026-11-02, commit `f57285f`).** Billing gates lengkap:
  platform migration `0006` (`subscriptions` + `invoices`); Laravel `TenantBilling`
  (rollover trial/période → past_due; dunning **D-7/D-1 email via Mailpit :1025**;
  suspend-overdue grace-5d → tenants.suspended + audit + FastApi invalidate;
  markPaid → active + perpanjang). Provisioner finalize — **ensureTrialSubscription**
  (trial days dari `plans`); 3 cron harian (`tenants:rollover|dunning|;
  `suspend-overdue`); `migrate_all_tenants.py` fan-out + drift report;
  mutation `tenantCacheInvalidate` (platform, guard superadmin). Siklus nyata:
  yadika expired → rollover → suspend → markPaid → active ✓ (+ Mailpit email verified).
  Sisa: PC-2 kecil (progress widget/card health) · PC-4 opsional (header sudah).
- **PC-3 jadi (2026-11-02, commit `da83ab8`).** `app/db/tenant_router.py`:
  TenantCatalog (cache 300s) + TenantRouter engine-LRU per tenant DB;
  GraphQL authenticate = catalog resolve + status gate (`TENANT_NOT_FOUND` /
  `TENANT_SUSPENDED`) + context.db; login/refresh/logout routing per subdomain
  JWT→org; config engine & schools dis-fed engine tenant (bukan global).
  `onboarding.createOrganization` auto-insert catalog row (hybrid R10, pooled);
  platform migration `0005`: `tenants.db_name` non-unique (pooled multi-org);
  `seed_tenants_catalog` backfill. **Test PC-3: login `owner@yadika.sch.id`
  di DB dedicated-nya sendiri ✓; suspended → 403-like gate ✓; TP11 spoof
  X-Tenant-Host → engine tetap dari JWT (tanpa leak) ✓. Total 41 passed.**
- **Fase 1 lanjutan jadi (2026-10-30).** Wizard A (platform):
  `platformLogin` + `createOrganization` (guard `platform.organization.create`,
  superadmin-only; buat org + owner tepat-1 + org settings; audit di
  `platform_audit_logs`); Wizard B: `createSchool` (guard `org.school.create`);
  **RBAC loop utuh**: `assignRole`/`unassignRole` (invariant D1–D6, allowlist `it`
  **dari config engine** — `school.it_assignable_roles` / `it_can_manage_admins`,
  unassign → revoke sessions, last-admin D5, self-avoid D3) + **audit writer**
  allow & deny (`audit.py` role.assign/role.unassign + denied). Seed
  `seed_platform` (super@edulink.id). **37 test pass** (28 unit + 9 DB).
  ⚠️ Activation codes siswa/ortu ditunda ke Fase 2 (butuh tabel
  `students`/`guardians`); `own_subject` narrowing idem.
- **Refactor backend feature-based selesai inti (2026-12-20; dokumen plan 30-34 sudah dihapus pasca-implementasi).** Frontend ter-group di `frontend/client|app/teacher|app/education|packages/*`; GraphQL tenant 12 fitur di `backend/app/features/*/api` dengan SELURUH SQL di `infrastructure/repository.py` (0 sa_text di api), schema SDL identik 31.256 char; shared kernel `app/shared/` (AppError, UoW, typed config, logging JSON→OTLP→OpenObserve); mypy strict `app/features`+`app/shared` 0 error (85 file) + ruff bersih, gate di CI; cleanup index 168→160 (0027–0028) + rename 10 kolom generik (0029) ter-fan-out pooled/template/dedicated; bug laten Permission.SCHOOL_MANAGE/STUDENT_MANAGE/ATTENDANCE_MANAGE dipetakan ke permission granular. Verifikasi: backend 115 passed/40 skipped (default), 153 passed/2 skipped (DB), guard frontend 54/54, docker build client OK.
- **CBT / Ujian daring + proctoring browser (plans/32, 2026-12-20).** Tenant migration
  `0025_cbt_exam` (exams, exam_questions/options, exam_attempts, exam_answers, exam_events —
  semua RLS) + 10 config key `exam.*` (registry 65). Backend `app/api/graphql/cbt.py`
  (merge schema tenant) + `services/cbt.py`: create/publish/close/delete exam, add/delete
  soal MCQ, start attempt (snapshot acak soal/opsi, timer server), autosave jawaban,
  submit/auto-submit (`manual|time_expired|violation_limit`), auto-grade, notifikasi siswa,
  monitoring guru + timeline event. Proctoring: `frontend/packages/mobile-core/src/exam-proctor.ts`
  mendeteksi `tab_hidden` (visibilitychange: ganti tab/minimize/app lain/lock),
  `window_blur`, `fullscreen_exit`, `copy/cut/paste` (+preventDefault), `contextmenu`,
  `print_attempt`, `pagehide` keepalive, dengan arm delay config; server debounce 3 dtk
  mencegah double-count (tab hidden + blur) dan menghitung pelanggaran; batas → auto-submit.
  PWA guru: `/exams`, `/exams/:id` (editor soal + monitor peserta + aktivitas); PWA siswa
  `education`: `/exams`, `/exams/:examId` (tata tertib → kerjakan → modal peringatan →
  hasil/pembahasan), heartbeat sinkron status/timer. Verifikasi: backend default 105 passed /
  40 skipped; DB target 27 passed (termasuk `test_exam_cbt.py` 3 passed); guard + proctor
  harness 53 pass; build teacher/education/client hijau; live smoke API `:8101` sukses;
  uji live browser PWA: autosave, tab switch → modal peringatan (1/3), reload → 2/3, window
  blur nyata → auto-submit 3/3 (skor 10/10) + timeline guru; bug field `attemptId` pada
  `ExamSaveAnswerResultGql` ditemukan live & diperbaiki (+assertion test). Data live
  dibersihkan. Batas jujur: browser tidak bisa mencegah ganti tab; event = bukti review.
