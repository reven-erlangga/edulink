import type { Page } from '@playwright/test';

/** Base class for all Page Objects: shared navigation + text polling helpers. */
export abstract class BasePage {
  constructor(protected readonly page: Page) {}

  async goto(url: string): Promise<void> {
    await this.page.goto(url, { waitUntil: 'domcontentloaded' });
  }

  async bodyText(): Promise<string> {
    return this.page.evaluate(() => document.body?.innerText ?? '');
  }

  async bodyIncludes(text: string, timeoutMs = 30_000): Promise<boolean> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const found = await this.page
        .evaluate((t: string) => document.body?.innerText?.includes(t) ?? false, text)
        .catch(() => false);
      if (found) return true;
      await this.page.waitForTimeout(500);
    }
    return false;
  }

  async waitMs(ms: number): Promise<void> {
    await this.page.waitForTimeout(ms);
  }
}
