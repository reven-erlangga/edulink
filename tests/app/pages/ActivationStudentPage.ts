import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Client SSR student activation page — `/auth/activate-student`. */
export class ActivationStudentPage extends BasePage {
  readonly nis = () => this.page.locator('input[name="nis"]');
  readonly code = () => this.page.locator('input[name="code"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly submit = () => this.page.locator('button[type="submit"]');

  /**
   * Open the link as delivered by email / copied by the admin.
   * Tenant is never taken from the URL — it comes from the server Host.
   */
  async openWithLink(code: string): Promise<void> {
    const qs = new URLSearchParams({ code });
    await this.goto(`${URLS.client}/auth/activate-student?${qs.toString()}`);
    await this.nis().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async expectPrefilled(code: string): Promise<void> {
    await expect(this.code()).toHaveValue(code);
  }

  /** Fill NIS + chosen password and submit; resolves when the result redirect lands. */
  async submitActivation(nis: string, password: string): Promise<void> {
    await this.nis().fill(nis);
    await this.password().fill(password);
    await this.submit().click();
    await this.page.waitForURL(/\/auth\/activate-student\?/, { timeout: 20_000 });
  }

  async expectActivated(): Promise<void> {
    await expect(this.page).toHaveURL(/ok=1/);
  }

  async expectRejected(errorCode: string): Promise<void> {
    await expect(this.page).toHaveURL(new RegExp(`error=${errorCode}`));
  }
}
