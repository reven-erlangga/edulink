# Testing guide

Three layers, split by responsibility:

| Folder | Layer | Runner | What it covers |
|---|---|---|---|
| `tests/backend/` | Backend API | Playwright Test (`backend-api` project) | GraphQL contract + API workflows against `:8100` |
| `tests/frontend/` | Frontend unit | Node test runner (`node --test`) | Pure TS/Svelte logic + structural guards (no browser) |
| `tests/app/` | App E2E | Playwright Test (`app-e2e` project) | Browser flows for admin (`:4321`), teacher (`:4323`), education (`:4324`) |
| `tests/auth/` | Auth audit E2E | Playwright Test (`auth-e2e` project) | Login failed/success/logout audit records with client IP in OpenObserve (`:8102` + `:5080`) |
| `tests/support/` | Shared helpers | — | URLs (`EDULINK_AUTH_URL`, client/teacher/education), demo accounts (`teacher@`, `student@`, `parent@`), `EdulinkApi` (auth REST sessions + legacy GraphQL helper) |

Python backend unit/integration tests remain colocated in `backend/tests/` and run with pytest:

```bash
pnpm test                   # frontend + backend + auth (unit/feature)
pnpm test:frontend          # node --test tests/frontend/unit/*.test.mjs
pnpm test:backend           # pytest (unit; DB tests skipped unless EDULINK_DB_TESTS=1)
pnpm test:backend:db        # pytest with EDULINK_DB_TESTS=1
pnpm test:auth              # go test ./... in apps/auth
pnpm test:auth:unit         # auth config/password/biz/data unit tests
pnpm test:auth:feature      # auth HTTP feature tests
pnpm test:e2e:api           # Playwright project backend-api
pnpm test:e2e:app           # Playwright project app-e2e
pnpm test:e2e:auth          # Playwright project auth-e2e (auth + Fluent Bit + OpenObserve running)
pnpm test:e2e               # all Playwright projects
```

## Page Object Model (app E2E)

```
tests/app/
  pages/        # one class per page/screen (BasePage, LoginPage, AdminConfigPage, ...)
  fixtures/     # Playwright test.extend fixtures exposing page objects + session seeding
  specs/        # only assertions and user journeys; selectors live in pages/
```

- Page objects extend `BasePage` and receive the Playwright `Page` in the constructor.
- Specs import `test`/`expect` from `../fixtures/test`; fixtures expose `loginPage`,
  `adminConfigPage`, `adminSidebarPage`, `usersPage`, `educationAttendancePage`,
  `educationAttendanceDetailPage`, `teacherAttendancePage`, and `api`.
- App specs authenticate by seeding the app session token via `seedAppSession(page, token)`
  (hydrated from `api.login(...)`, which now calls apps/auth REST `/api/v1/auth/login`)
  or by UI login through `LoginPage`.
- `tests/app/specs/session-lifecycle.spec.ts` covers Hydra source mapping, revoke-one /
  revoke-all cache invalidation, RP-initiated logout SSO, and the devices page source label.

## Test Pyramid Structure

The suite follows the Test Pyramid: many fast unit tests, focused feature/API
tests, and a small number of E2E journeys.

| Layer | Location | Runner | Command |
|---|---|---|---|
| Unit (majority) | `tests/frontend/unit/`, `apps/auth/tests/unit/` | node:test, go test | `pnpm test:frontend`, `pnpm test:auth:unit` |
| Feature / service | `apps/auth/tests/feature/` | go test | `pnpm test:auth:feature` |
| E2E (few, central) | `tests/app/`, `tests/auth/` | Playwright `app-e2e`, `auth-e2e` | `pnpm test:e2e:app`, `pnpm test:e2e:auth` |
| Integration (per service) | `apps/*/tests/integration/` | go test `-tags integration`, pytest, cargo, mvn | `pnpm test:auth:integration`, `pnpm test:platform:integration` |

See `../.agents/rules/testing.md` for the binding layer definitions and rules.

## Auth audit E2E

`tests/auth` exercises the live audit pipeline: it sends a failed login, a
successful login, and logout with unique `X-Forwarded-For` client IPs, then
polls OpenObserve stream `auth_audit` for all three records and asserts each
record carries the matching client IP. Start the stack with
`COMPOSE_PROFILES=sso,email,observability` (Fluent Bit tails the shared
`edulink-auth-audit-logs` volume written by `apps/auth`).

| Variable | Default | Purpose |
|---|---|---|
| `EDULINK_AUTH_URL` | `http://localhost:8102` | Auth service base URL |
| `OPENOBSERVE_URL` | `http://localhost:5080` | OpenObserve base URL |
| `OPENOBSERVE_ORG` | `default` | OpenObserve org |
| `ZO_ROOT_USER_EMAIL` / `ZO_ROOT_USER_PASSWORD` | local dev defaults | OpenObserve Basic auth |
| `AUTH_E2E_TENANT` / `AUTH_E2E_EMAIL` / `AUTH_E2E_PASSWORD` / `AUTH_E2E_ROLE` | demo owner credentials | Login used for the success/logout audit |
| `AUTH_E2E_AUDIT_TIMEOUT_MS` | `30000` | Poll timeout for Fluent Bit delivery |

```bash
pnpm test:e2e:auth
```

## Reporting

Playwright writes the **playwright-smart-reporter** dashboard to
`.e2e/smart-report.html` (history in `.e2e/test-history.json`, artifacts in
`.e2e/results/`). Open the HTML file directly in a browser after a run; the
`list` reporter is also enabled for terminal output.

ReportPortal (self-hosted, `COMPOSE_PROFILES=reporting`) is integrated through
the shared `RP_*` environment contract. When `RP_API_KEY` is set:

- Playwright adds `@reportportal/agent-js-playwright` automatically.
- `pnpm test:frontend` / `tests/frontend/unit` uses the custom node:test reporter.
- `run-go-tests.sh` / `pnpm test:auth*` streams `go test -json` to `gorp report test2json`.

```bash
# Start self-hosted ReportPortal (http://localhost:8090)
COMPOSE_PROFILES=reporting docker compose up -d

export RP_ENDPOINT=http://localhost:8090
export RP_PROJECT=edulink
export RP_API_KEY=<api-key-from-profile>
export RP_LAUNCH=local-e2e

pnpm test:e2e
# Local dashboard remains available at .e2e/smart-report.html
```

See `../infra/reportportal/README.md` and `../scripts/reportportal/` for setup,
layer attributes, CI examples, and troubleshooting.
