import type { Browser, Page, Playwright } from '@playwright/test';

/**
 * Blood Browser (https://bloodbrowser.context.dev) is a lightweight
 * Chromium-compatible engine (single ~26 MB binary, no Chromium download)
 * that serves CDP via `blood-browser serve --cdp`.
 *
 * Set BLOOD_BROWSER_CDP_URL (e.g. http://127.0.0.1:9222) to route browser
 * journeys through it; when unset, Playwright's bundled Chromium is used.
 */
export const BLOOD_BROWSER_CDP_URL = process.env.BLOOD_BROWSER_CDP_URL ?? '';

export function bloodBrowserEnabled(): boolean {
  return BLOOD_BROWSER_CDP_URL.length > 0;
}

export async function connectBloodBrowser(
  playwright: Playwright,
): Promise<{ browser: Browser; page: Page }> {
  const browser = await playwright.chromium.connectOverCDP(BLOOD_BROWSER_CDP_URL);
  const context = browser.contexts()[0] ?? (await browser.newContext());
  const page = context.pages()[0] ?? (await context.newPage());
  return { browser, page };
}
