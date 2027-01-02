import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** MFA second-step page — `/auth/mfa` (TOTP code after password login). */
export class MfaLoginPage extends BasePage {
  readonly code = () => this.page.locator('input[name="code"]');
  readonly submit = () => this.page.getByRole('button', { name: /Verifikasi|Verify/i });
  readonly alert = () => this.page.getByRole('alert');

  async expectOpen(): Promise<void> {
    await expect(this.page).toHaveURL(/\/auth\/mfa/);
    await expect(this.code()).toBeVisible();
  }

  async submitCode(code: string): Promise<void> {
    await this.code().fill(code);
    await this.submit().click();
  }

  async expectRejected(): Promise<void> {
    await expect(this.alert()).toBeVisible();
    await expect(this.page).toHaveURL(/\/auth\/mfa/);
  }

  async expectCompleted(): Promise<void> {
    await expect(this.page).not.toHaveURL(/\/auth\/mfa/);
    await expect(this.page).not.toHaveURL(/\/auth\/login/);
    await this.page.waitForLoadState('domcontentloaded');
    void URLS;
  }
}
