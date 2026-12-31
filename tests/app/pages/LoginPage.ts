import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { DEMO_ACCOUNTS, DEMO_PASSWORD, URLS } from '../../support/env';

/** Client (admin) SSR login page — `/auth/login`. */
export class LoginPage extends BasePage {
  readonly identifier = () => this.page.locator('input[name="identifier"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly submit = () => this.page.locator('button[type="submit"]');

  async open(): Promise<void> {
    await this.goto(`${URLS.client}/auth/login`);
    await this.identifier().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async login(email: string, password = DEMO_PASSWORD): Promise<void> {
    await this.open();
    await this.identifier().fill(email);
    await this.password().fill(password);
    await this.submit().click();
    await this.page.waitForURL((url) => !url.pathname.startsWith('/auth/'), { timeout: 20_000 });
    await expect(this.page).not.toHaveURL(/\/auth\/login/);
  }

  async loginAsAdmin(): Promise<void> {
    await this.login(DEMO_ACCOUNTS.owner);
  }
}
