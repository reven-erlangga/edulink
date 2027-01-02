import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Teacher / education SPA public forgot-password route — two states. */
export class MobileForgotPasswordPage extends BasePage {
  constructor(
    page: import('@playwright/test').Page,
    private readonly baseUrl: string,
  ) {
    super(page);
  }

  readonly identifier = () => this.page.locator('input[name="identifier"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly confirmPassword = () => this.page.locator('input[name="confirmPassword"]');
  readonly submit = () => this.page.locator('button[type="submit"]');
  readonly alert = () => this.page.locator('[role="alert"]');
  readonly policyHints = () => this.page.locator('ul li');

  async open(): Promise<void> {
    await this.goto(`${this.baseUrl}/forgot-password`);
    await this.identifier().waitFor({ state: 'visible', timeout: 20_000 });
  }

  async openWithToken(token: string): Promise<void> {
    await this.goto(`${this.baseUrl}/forgot-password?token=${encodeURIComponent(token)}`);
    await this.password().waitFor({ state: 'visible', timeout: 20_000 });
  }

  async submitReset(password: string, confirm = password): Promise<void> {
    await this.password().fill(password);
    await this.confirmPassword().fill(confirm);
    await this.submit().click();
  }

  async expectRequestState(): Promise<void> {
    await expect(this.identifier()).toBeVisible();
    await expect(this.password()).toHaveCount(0);
  }

  async expectResetState(): Promise<void> {
    await expect(this.password()).toBeVisible();
    await expect(this.confirmPassword()).toBeVisible();
  }
}

export function teacherForgotPassword(page: import('@playwright/test').Page): MobileForgotPasswordPage {
  return new MobileForgotPasswordPage(page, URLS.teacher);
}

export function educationForgotPassword(page: import('@playwright/test').Page): MobileForgotPasswordPage {
  return new MobileForgotPasswordPage(page, URLS.education);
}
