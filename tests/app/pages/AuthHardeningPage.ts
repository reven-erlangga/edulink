import type { APIResponse, Cookie } from '@playwright/test';
import { BasePage } from './BasePage';
import { DEMO_ACCOUNTS, URLS } from '../../support/env';

/** Client auth pages/API used by cookie, CSRF & browser-hardening journeys. */
export class AuthHardeningPage extends BasePage {
  readonly csrfInput = () => this.page.locator('input[name="_csrf"]');
  readonly identifier = () => this.page.locator('input[name="identifier"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly submit = () => this.page.locator('form[action="/api/auth/login"] button[type="submit"]');

  async openLogin(): Promise<void> {
    await this.goto(`${URLS.client}/auth/login`);
    await this.csrfInput().first().waitFor({ state: 'attached', timeout: 15_000 });
  }

  async csrfToken(): Promise<string> {
    return (await this.csrfInput().first().inputValue()).trim();
  }

  async cookie(name: string): Promise<Cookie | undefined> {
    return (await this.page.context().cookies()).find((c) => c.name === name);
  }

  async loginAsAdmin(): Promise<void> {
    await this.identifier().fill(DEMO_ACCOUNTS.owner);
    await this.password().fill('demo-password');
    await this.submit().click();
    await this.page.waitForURL((url) => !url.pathname.startsWith('/auth/'), { timeout: 20_000 });
  }

  async attemptCrossOriginLogin(origin: string): Promise<APIResponse> {
    return this.page.context().request.post(`${URLS.client}/api/auth/login`, {
      maxRedirects: 0,
      headers: { origin },
      form: {
        identifier: DEMO_ACCOUNTS.owner,
        password: 'demo-password',
      },
    });
  }

  async attemptLogoutWithoutCsrf(origin: string): Promise<APIResponse> {
    return this.page.context().request.post(`${URLS.client}/api/auth/logout`, {
      maxRedirects: 0,
      headers: { origin },
    });
  }

  async logoutWithCsrf(origin: string, csrfToken: string): Promise<APIResponse> {
    return this.page.context().request.post(`${URLS.client}/api/auth/logout`, {
      maxRedirects: 0,
      headers: { origin, 'x-csrf-token': csrfToken },
    });
  }

  async attemptGetLogout(): Promise<APIResponse> {
    return this.page.context().request.get(`${URLS.client}/api/auth/logout`, {
      maxRedirects: 0,
      headers: { origin: URLS.client },
    });
  }
}
