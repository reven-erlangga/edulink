import { defineConfig, type ReporterDescription } from '@playwright/test';
import { URLS } from './tests/support/env';
import { playwrightReportPortalReporter } from './tests/support/reportportal';

/**
 * Playwright Test configuration for the whole `/tests` tree:
 * - `app-e2e`: browser tests for admin, teacher, and education apps (POM)
 * - `auth-e2e`: auth audit pipeline tests against live auth + OpenObserve
 *
 * Reports: playwright-smart-reporter (single file, opens over file://) plus list.
 * When RP_API_KEY is set, adds @reportportal/agent-js-playwright.
 */
const reporters: ReporterDescription[] = [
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
];
const reportPortal = playwrightReportPortalReporter('e2e', 'frontend');
if (reportPortal) reporters.push(reportPortal);

export default defineConfig({
  testDir: './tests',
  outputDir: './.e2e/results',
  fullyParallel: false,
  workers: 1,
  retries: 0,
  forbidOnly: Boolean(process.env.CI),
  timeout: 90_000,
  expect: { timeout: 15_000 },
  reporter: reporters,
  use: {
    baseURL: URLS.client,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
    ignoreHTTPSErrors: true,
  },
  projects: [
    {
      name: 'app-e2e',
      testDir: './tests/app',
      testMatch: '**/*.spec.ts',
    },
    {
      name: 'auth-e2e',
      testDir: './tests/auth',
      testMatch: '**/*.spec.ts',
      use: { baseURL: URLS.auth },
    },
  ],
});
