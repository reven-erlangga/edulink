import { defineConfig } from '@playwright/test';
import { URLS } from './tests/support/env';

/**
 * Playwright Test configuration for the whole `/tests` tree:
 * - `backend-api`: GraphQL API contract/workflow tests (no browser needed)
 * - `app-e2e`: browser tests for admin, teacher, and education apps (POM)
 *
 * Reports: playwright-smart-reporter (single file, opens over file://) plus list.
 */
export default defineConfig({
  testDir: './tests',
  outputDir: './.e2e/results',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  forbidOnly: Boolean(process.env.CI),
  timeout: 90_000,
  expect: { timeout: 15_000 },
  reporter: [
    ['list'],
    [
      'playwright-smart-reporter',
      {
        outputFile: '.e2e/smart-report.html',
        historyFile: '.e2e/test-history.json',
        maxHistoryRuns: 20,
        relativeToCwd: true,
      },
    ],
  ],
  use: {
    baseURL: URLS.client,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
    ignoreHTTPSErrors: true,
  },
  projects: [
    {
      name: 'backend-api',
      testDir: './tests/backend',
      testMatch: '**/*.spec.ts',
    },
    {
      name: 'app-e2e',
      testDir: './tests/app',
      testMatch: '**/*.spec.ts',
    },
  ],
});
