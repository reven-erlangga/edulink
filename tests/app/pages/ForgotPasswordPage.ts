import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Client SSR forgot-password page — two states: request link / set new password. */
export class ForgotPasswordPage extends BasePage {
  readonly identifier = () => this.page.locator('input[name="identifier"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly confirmPassword = () => this.page.locator('input[name="confirmPassword"]');
  readonly submit = () => this.page.locator('button[type="submit"]');
  readonly alert = () => this.page.locator('[role="alert"]');
  readonly status = () => this.page.locator('[role="status"]');
  readonly policyHints = () => this.page.locator('main ul li');

  async open(tenant?: string): Promise<void> {
    const qs = tenant ? `?tenant=${encodeURIComponent(tenant)}` : '';
    await this.goto(`${URLS.client}/auth/forgot-password${qs}`);
    await this.identifier().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async openWithToken(token: string, tenant = 'demo'): Promise<void> {
    const qs = new URLSearchParams({ token, tenant });
    await this.goto(`${URLS.client}/auth/forgot-password?${qs.toString()}`);
    await this.password().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async openSent(tenant = 'demo'): Promise<void> {
    await this.goto(`${URLS.client}/auth/forgot-password?sent=1&tenant=${encodeURIComponent(tenant)}`);
    await this.status().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async openDone(): Promise<void> {
    await this.goto(`${URLS.client}/auth/forgot-password?ok=1`);
    await this.status().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async requestLink(identifier: string): Promise<void> {
    await this.identifier().fill(identifier);
    await this.submit().click();
    await this.page.waitForURL(/\/auth\/forgot-password\?/, { timeout: 20_000 });
  }

  async submitReset(password: string, confirm = password): Promise<void> {
    await this.password().fill(password);
    await this.confirmPassword().fill(confirm);
    await this.submit().click();
    await this.page.waitForURL(/\/auth\/forgot-password\?/, { timeout: 20_000 });
  }

  async expectRequestState(): Promise<void> {
    await expect(this.identifier()).toBeVisible();
    await expect(this.password()).toHaveCount(0);
  }

  async expectResetState(): Promise<void> {
    await expect(this.password()).toBeVisible();
    await expect(this.confirmPassword()).toBeVisible();
  }

  async expectGenericSent(): Promise<void> {
    await expect(this.page).toHaveURL(/sent=1/);
    await expect(this.status()).toBeVisible();
  }
}
