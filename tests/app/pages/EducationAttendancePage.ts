import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Education app (parent/student) attendance list page. */
export class EducationAttendancePage extends BasePage {
  async open(): Promise<void> {
    // Enter from the education home (real user flow) so Framework7 router is ready.
    await this.goto(`${URLS.education}/`);
    const entry = this.page.locator('a[href^="/attendance"]').first();
    await entry.waitFor({ state: 'visible', timeout: 25_000 });
    await entry.click();
    await this.page.waitForFunction(() => window.location.pathname === '/attendance', undefined, {
      timeout: 15_000,
    });
    await this.page.locator('a.edu-card').first().waitFor({ state: 'visible', timeout: 25_000 });
    // Let the Framework7 page transition finish before tapping a card.
    await this.waitMs(800);
  }

  sessionCards() {
    return this.page.locator('a.edu-card');
  }

  async cardCount(): Promise<number> {
    return this.sessionCards().count();
  }

  async firstCardText(): Promise<string> {
    return this.sessionCards().first().innerText();
  }

  async clickFirstSession(): Promise<void> {
    const card = this.sessionCards().first();
    await card.waitFor({ state: 'visible', timeout: 20_000 });
    await card.click();
    await this.page.waitForFunction(() => /\/attendance\/detail\//.test(window.location.pathname), undefined, {
      timeout: 15_000,
    });
    await this.waitMs(800);
  }

  async clickSessionByText(text: string): Promise<void> {
    const card = this.sessionCards().filter({ hasText: text }).first();
    await card.waitFor({ state: 'visible', timeout: 20_000 });
    await card.click();
    await this.page.waitForFunction(() => /\/attendance\/detail\//.test(window.location.pathname), undefined, {
      timeout: 15_000,
    });
    await this.waitMs(800);
  }
}
