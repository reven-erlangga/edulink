import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Admin settings/config page — interactive controls + theme toggle. */
export class AdminConfigPage extends BasePage {
  visibleSelect() {
    return this.page.getByRole('combobox').first();
  }

  async open(): Promise<void> {
    await this.goto(`${URLS.client}/settings/config`);
    await this.visibleSelect().waitFor({ state: 'visible', timeout: 20_000 });
    await this.waitMs(800);
  }

  async clickFirstSelect(): Promise<void> {
    // Pointer click: fails if an overlay blocks the select.
    await this.visibleSelect().click();
  }

  async toggleTheme(): Promise<{ before: string; state: Record<string, unknown> }> {
    const before = await this.page.evaluate(
      () => document.documentElement.dataset.theme || 'light',
    );
    await this.page.evaluate(() => {
      const button = Array.from(document.querySelectorAll('button')).find((node) =>
        /Switch to Dark mode|Switch to Light mode|Beralih ke mode/.test(
          node.getAttribute('aria-label') || '',
        ),
      ) as HTMLElement | null;
      button?.click();
    });
    await this.waitMs(1000);
    const state = await this.page.evaluate(() => {
      const header = document.querySelector('header');
      const rect = header?.getBoundingClientRect();
      const hit = rect ? document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2) : null;
      const style = header ? getComputedStyle(header) : null;
      return {
        theme: document.documentElement.dataset.theme,
        display: style?.display ?? null,
        visibility: style?.visibility ?? null,
        buttons: header?.querySelectorAll('button').length ?? 0,
        hitInHeader: Boolean(header && hit && header.contains(hit)),
      };
    });
    return { before, state };
  }
}
