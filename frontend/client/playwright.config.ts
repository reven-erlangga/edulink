import { defineConfig } from '@playwright/test';

/** E2E smoke MVP (#6): backend :8100 + client dev :4321 harus jalan (CI menyiapkannya). */
export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  use: { baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:4321' },
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : [
        {
          command: 'uv run uvicorn app.main:app --port 8100 || python -m uvicorn app.main:app --port 8100',
          cwd: '../../backend',
          url: 'http://localhost:8100/graphql',
          reuseExistingServer: true,
          timeout: 120_000,
        },
        {
          command: 'pnpm dev',
          url: 'http://localhost:4321',
          reuseExistingServer: true,
          timeout: 120_000,
          env: { EDULINK_BACKEND_URL: 'http://127.0.0.1:8100/graphql', TENANT_DEV_BYPASS: 'true' },
        },
      ],
});
