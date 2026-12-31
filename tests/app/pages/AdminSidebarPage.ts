import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Admin sidebar shell: collapse/expand, drill-in, scroll persistence. */
export class AdminSidebarPage extends BasePage {
  async open(path = '/'): Promise<void> {
    await this.goto(`${URLS.client}${path}`);
    await this.waitMs(1500);
  }

  async toggleCollapse(): Promise<string> {
    const result = await this.page.evaluate(() => {
      const button = Array.from(document.querySelectorAll('aside button')).find((node) =>
        /Ciutkan panel navigasi|Perluas panel navigasi|Collapse navigation panel|Expand navigation panel/.test(
          node.getAttribute('aria-label') || '',
        ),
      ) as HTMLElement | null;
      if (!button) return 'not-found';
      button.click();
      return 'clicked';
    });
    await this.waitMs(700);
    return result;
  }

  async isCollapsed(): Promise<string | null> {
    return this.page.evaluate(
      () => document.querySelector('aside')?.getAttribute('data-collapsed') ?? null,
    );
  }

  async prepareSidebarScroll(): Promise<{
    ok: boolean;
    max?: number;
    afterSet?: number;
    saved?: number;
    reason?: string;
  }> {
    await this.page.evaluate(async () => {
      const aside = document.querySelector('aside');
      if (!aside) return;
      const toggles = Array.from(aside.querySelectorAll('button')).filter((node) =>
        /Sekolah|Keuangan|Pengaturan|Data Orang|Akademik|Schools|Finance|Settings/.test(node.textContent || ''),
      );
      for (const toggle of toggles) (toggle as HTMLElement).click();
      await new Promise((resolve) => setTimeout(resolve, 500));
    });
    return this.page.evaluate(async () => {
      const aside = document.querySelector('aside');
      if (!aside) return { ok: false, reason: 'no-aside' };
      const candidates = Array.from(aside.querySelectorAll<HTMLElement>('*')).filter(
        (el) => el.scrollHeight > el.clientHeight + 40 && getComputedStyle(el).overflowY !== 'visible',
      );
      const viewport = candidates.sort(
        (a, b) => (b.scrollHeight - b.clientHeight) - (a.scrollHeight - a.clientHeight),
      )[0] ?? null;
      if (!viewport) return { ok: false, reason: 'no-viewport' };
      const max = viewport.scrollHeight - viewport.clientHeight;
      viewport.scrollTop = Math.max(80, Math.floor(max / 2));
      viewport.dispatchEvent(new Event('scroll', { bubbles: true }));
      await new Promise((resolve) => setTimeout(resolve, 400));
      return {
        ok: true,
        max,
        afterSet: viewport.scrollTop,
        saved: Number(localStorage.getItem('edulink:sidebar-scroll') || 0),
      };
    });
  }

  async sidebarScrollDiagnostics(): Promise<Record<string, unknown>> {
    return this.page.evaluate(() => {
      const aside = document.querySelector('aside');
      const nav = aside?.querySelector('nav') as HTMLElement | null;
      const osViewport = aside?.querySelector('.os-viewport') as HTMLElement | null;
      return {
        asideCount: document.querySelectorAll('aside').length,
        hasOsViewport: Boolean(osViewport),
        navScrollTop: nav?.scrollTop ?? null,
        osvScrollTop: osViewport?.scrollTop ?? null,
        navClass: (nav?.className ?? '').slice(0, 80),
        lsRaw: localStorage.getItem('edulink:sidebar-scroll'),
      };
    });
  }

  async clickNavLink(href: string, expectedUrl?: RegExp): Promise<boolean> {
    const clicked = await this.page.evaluate((target) => {
      const link = Array.from(document.querySelectorAll('aside a')).find(
        (node) => node.getAttribute('href') === target,
      ) as HTMLElement | null;
      if (!link) return false;
      link.click();
      return true;
    }, href);
    if (clicked && expectedUrl) {
      await this.page.waitForURL(expectedUrl, { timeout: 15_000 }).catch(() => undefined);
      await this.waitMs(1500);
    }
    return clicked;
  }

  async scrollTop(): Promise<number> {
    return this.page.evaluate(() => {
      const aside = document.querySelector('aside');
      if (!aside) return -1;
      const candidates = Array.from(aside.querySelectorAll<HTMLElement>('*')).filter(
        (el) => el.scrollHeight > el.clientHeight + 40 && getComputedStyle(el).overflowY !== 'visible',
      );
      const viewport = candidates.sort(
        (a, b) => (b.scrollHeight - b.clientHeight) - (a.scrollHeight - a.clientHeight),
      )[0] ?? null;
      return viewport ? viewport.scrollTop : -1;
    });
  }

  async scrollAndReport(): Promise<{ ok: boolean; top: number }> {
    return this.page.evaluate(async () => {
      const aside = document.querySelector('aside');
      if (!aside) return { ok: false, top: -1 };
      const candidates = Array.from(aside.querySelectorAll<HTMLElement>('*')).filter(
        (el) => el.scrollHeight > el.clientHeight + 40 && getComputedStyle(el).overflowY !== 'visible',
      );
      const viewport = candidates.sort(
        (a, b) => (b.scrollHeight - b.clientHeight) - (a.scrollHeight - a.clientHeight),
      )[0] ?? null;
      if (!viewport) return { ok: false, top: -1 };
      viewport.scrollTop = Math.max(80, Math.floor((viewport.scrollHeight - viewport.clientHeight) / 2));
      viewport.dispatchEvent(new Event('scroll', { bubbles: true, cancelable: true }));
      await new Promise((resolve) => setTimeout(resolve, 400));
      return { ok: true, top: viewport.scrollTop };
    });
  }

  async drilledSubjectsState(): Promise<{ hasBackButton: boolean; hasChildren: boolean; hasMainSections: boolean }> {
    return this.page.evaluate(() => {
      const aside = document.querySelector('aside');
      const text = aside?.innerText || '';
      const backButton = Array.from(aside?.querySelectorAll('button') || []).find((button) =>
        /Mata Pelajaran|Subjects/.test(button.getAttribute('aria-label') || ''),
      );
      return {
        hasBackButton: Boolean(backButton),
        hasChildren: text.includes('Daftar Mata Pelajaran') && text.includes('Kurikulum'),
        hasMainSections: text.includes('Keuangan') || text.includes('Finance'),
      };
    });
  }

  async clickDrillBack(): Promise<void> {
    await this.page.evaluate(() => {
      const aside = document.querySelector('aside');
      const button = Array.from(aside?.querySelectorAll('button') || []).find((node) =>
        /Mata Pelajaran|Subjects/.test(node.getAttribute('aria-label') || ''),
      ) as HTMLElement | null;
      button?.click();
    });
    await this.waitMs(900);
  }
}
