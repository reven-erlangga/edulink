import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Client SSR guardian activation page — `/auth/activate-guardian`. */
export class ActivationGuardianPage extends BasePage {
  readonly subdomain = () => this.page.locator('input[name="subdomain"]');
  readonly code = () => this.page.locator('input[name="code"]');
  readonly email = () => this.page.locator('input[name="email"]');
  readonly fullName = () => this.page.locator('input[name="fullName"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly consent = () => this.page.locator('input[name="consent"]');
  readonly submit = () => this.page.locator('button[type="submit"]');

  /** Open the link as delivered by email / copied by the admin. */
  async openWithLink(code: string, subdomain = 'demo'): Promise<void> {
    const qs = new URLSearchParams({ code, subdomain });
    await this.goto(`${URLS.client}/auth/activate-guardian?${qs.toString()}`);
    await this.subdomain().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async expectPrefilled(code: string, subdomain = 'demo'): Promise<void> {
    await expect(this.code()).toHaveValue(code);
    await expect(this.subdomain()).toHaveValue(subdomain);
  }

  /** Fill the guardian form (incl. required consent) and submit. */
  async submitActivation(email: string, fullName: string, password: string): Promise<void> {
    await this.email().fill(email);
    await this.fullName().fill(fullName);
    await this.password().fill(password);
    await this.consent().check();
    await this.submit().click();
    await this.page.waitForURL(/\/auth\/activate-guardian\?/, { timeout: 20_000 });
  }

  async expectActivated(): Promise<void> {
    await expect(this.page).toHaveURL(/ok=1/);
  }
}
