import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Client settings security page — `/settings/profile/security` (MFA + email verification). */
export class SecurityPage extends BasePage {
  readonly mfaStatus = () => this.page.getByTestId('mfa-status');
  readonly mfaSecret = () => this.page.getByTestId('mfa-secret');
  readonly emailStatus = () => this.page.getByTestId('email-verification-status');
  readonly enrollStart = () => this.page.getByRole('button', { name: /Mulai aktivasi|Start MFA/i });
  readonly confirm = () => this.page.getByRole('button', { name: /Aktifkan MFA|Enable MFA/i });
  readonly disable = () => this.page.getByRole('button', { name: /Nonaktifkan MFA|Disable MFA/i });
  readonly codeInput = () => this.page.getByTestId('mfa-confirm-form').locator('input[name="code"]');
  readonly emailCodeInput = () => this.page.getByTestId('email-verify-form').locator('input[name="code"]');
  readonly passwordInput = () => this.page.locator('input[name="password"]');
  readonly emailRequest = () => this.page.getByRole('button', { name: /Kirim kode verifikasi|Send verification code/i });
  readonly emailVerify = () => this.page.getByRole('button', { name: /Verifikasi email|Verify email/i });

  async open(): Promise<void> {
    await this.goto(`${URLS.client}/settings/profile/security`);
    await this.page.waitForLoadState('domcontentloaded');
  }

  async secret(): Promise<string> {
    await expect(this.mfaSecret()).toBeVisible();
    return (await this.mfaSecret().innerText()).trim();
  }

  async startEnrollment(): Promise<string> {
    await this.enrollStart().click();
    return this.secret();
  }

  async confirmEnrollment(code: string): Promise<void> {
    await this.codeInput().fill(code);
    await this.confirm().click();
    await expect(this.mfaStatus()).toBeVisible({ timeout: 15_000 });
  }

  async disableMfa(password: string): Promise<void> {
    await this.passwordInput().fill(password);
    await this.disable().click();
    await expect(this.enrollStart()).toBeVisible({ timeout: 15_000 });
  }

  async requestEmailCode(): Promise<void> {
    await this.emailRequest().click();
    await this.page.waitForURL(/ok=email-code-sent/, { timeout: 15_000 });
  }

  async verifyEmail(code: string): Promise<void> {
    await this.emailCodeInput().fill(code);
    await this.emailVerify().click();
    await expect(this.emailStatus()).toContainText(/terverifikasi|verified/i, { timeout: 15_000 });
  }
}
