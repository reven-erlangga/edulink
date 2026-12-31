# Testing guide

Three layers, split by responsibility:

| Folder | Layer | Runner | What it covers |
|---|---|---|---|
| `tests/backend/` | Backend API | Playwright Test (`backend-api` project) | GraphQL contract + API workflows against `:8100` |
| `tests/frontend/` | Frontend unit | Node test runner (`node --test`) | Pure TS/Svelte logic + structural guards (no browser) |
| `tests/app/` | App E2E | Playwright Test (`app-e2e` project) | Browser flows for admin (`:4321`), teacher (`:4323`), education (`:4324`) |
| `tests/support/` | Shared helpers | — | URLs, demo accounts, `EdulinkApi` GraphQL client |

Python backend unit/integration tests remain colocated in `backend/tests/` and run with pytest:

```bash
pnpm test:frontend          # node --test tests/frontend/unit/*.test.mjs
pnpm test:backend           # pytest (unit; DB tests skipped unless EDULINK_DB_TESTS=1)
pnpm test:backend:db        # pytest with EDULINK_DB_TESTS=1
pnpm test:e2e:api           # Playwright project backend-api
pnpm test:e2e:app           # Playwright project app-e2e
pnpm test:e2e               # both Playwright projects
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
  (hydrated from `api.login(...)`) or by UI login through `LoginPage`.

## Reporting

Playwright writes the **playwright-smart-reporter** dashboard to
`.e2e/smart-report.html` (history in `.e2e/test-history.json`, artifacts in
`.e2e/results/`). Open the HTML file directly in a browser after a run; the
`list` reporter is also enabled for terminal output.

```bash
pnpm test:e2e
# then open:
#   .e2e/smart-report.html
```
