import { defineConfig } from '@playwright/test';

/** E2E smoke MVP (#6): backend :8100 + client dev :4321 (portal :4322 via PORTAL_BASE_URL). */
export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  // Backend e2e satu worker (uvicorn) — paralel penuh membuat request portal
  // (PHP→FastAPI) kelaparan dan flaky. Batasi konkurensi.
  workers: 2,
  projects: [
    {
      name: 'client',
      testIgnore: ['portal-smoke.spec.ts'],
      use: {
        baseURL: process.env.E2E_BASE_URL ?? 'http://demo.localhost:4321',
        // E2E_VIDEO=1 → rekam .webm tiap test (untuk ditonton/dinilai); CI tanpa env = tanpa video.
        video: process.env.E2E_VIDEO === '1' ? 'on' : undefined,
        trace: 'retain-on-failure',
      },
    },
    {
      name: 'portal',
      testMatch: ['portal-smoke.spec.ts'],
      use: {
        baseURL: process.env.PORTAL_BASE_URL ?? 'http://127.0.0.1:4322',
        video: process.env.E2E_VIDEO === '1' ? 'on' : undefined,
        trace: 'retain-on-failure',
      },
    },
  ],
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
          // astro dev/preview mem-fork ke background (parent exit) — jalankan entry server langsung.
          command: 'pnpm build && PORT=4321 HOST=127.0.0.1 node dist/server/entry.mjs',
          url: 'http://demo.localhost:4321/auth/login',
          reuseExistingServer: true,
          timeout: 300_000,
          env: { EDULINK_BACKEND_URL: 'http://127.0.0.1:8100/graphql', TENANT_DEV_BYPASS: 'true', PORT: '4321', HOST: '127.0.0.1' },
        },
        {
          command: 'php artisan serve --port=4322',
          cwd: '../../portal',
          url: 'http://127.0.0.1:4322/admin/login',
          reuseExistingServer: true,
          timeout: 120_000,
          env: {
            DB_CONNECTION: 'pgsql',
            DB_HOST: '127.0.0.1',
            DB_PORT: '5432',
            DB_DATABASE: 'edulink_platform',
            DB_USERNAME: 'edulink_portal',
            DB_PASSWORD: 'edulink-portal',
            HASH_DRIVER: 'argon2id',
            CACHE_STORE: 'array',
            SESSION_DRIVER: 'file',
            APP_URL: 'http://127.0.0.1:4322',
            no_proxy: 'localhost,127.0.0.1',
            NO_PROXY: 'localhost,127.0.0.1',
          },
        },
      ],
});
