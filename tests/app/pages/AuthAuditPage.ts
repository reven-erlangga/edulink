import type { APIResponse } from '@playwright/test';
import { BasePage } from './BasePage';
import { DEMO_ACCOUNTS, DEMO_PASSWORD, URLS } from '../../support/env';

/** Login + internal metrics probes used by the audit/observability journey. */
export class AuthAuditPage extends BasePage {
  readonly identifier = () => this.page.locator('input[name="identifier"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly submit = () => this.page.locator('form[action="/api/auth/login"] button[type="submit"]');
  readonly alert = () => this.page.locator('[role="alert"]');

  async openLogin(): Promise<void> {
    await this.goto(`${URLS.client}/auth/login`);
    await this.identifier().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async attemptLogin(identifier: string, password: string): Promise<void> {
    await this.identifier().fill(identifier);
    await this.password().fill(password);
    await this.submit().click();
    await this.page.waitForURL((url) => url.pathname.startsWith('/auth/login') && url.searchParams.has('error'), {
      timeout: 20_000,
    });
  }

  async loginAsAdmin(): Promise<void> {
    await this.identifier().fill(DEMO_ACCOUNTS.owner);
    await this.password().fill(DEMO_PASSWORD);
    await this.submit().click();
    await this.page.waitForURL((url) => !url.pathname.startsWith('/auth/'), { timeout: 20_000 });
  }

  async errorText(): Promise<string> {
    return (await this.alert().innerText()).trim();
  }

  async metrics(): Promise<APIResponse> {
    return this.page.context().request.get(`${URLS.auth}/metrics`);
  }
}
