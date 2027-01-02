import { expect } from '@playwright/test';
import { BasePage } from './BasePage';
import { URLS } from '../../support/env';

/** Client settings page — `/settings/profile/devices` (session source + revoke). */
export class DevicesPage extends BasePage {
  readonly sessionSources = () => this.page.getByTestId('session-source');
  readonly revokeButtons = () => this.page.getByRole('button', { name: /Cabut|Revoke/i });

  async open(): Promise<void> {
    await this.goto(`${URLS.client}/settings/profile/devices`);
    await this.page.waitForLoadState('domcontentloaded');
    await this.sessionSources().first().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async sourceLabels(): Promise<string[]> {
    return (await this.sessionSources().allInnerTexts()).map((s) => s.trim());
  }

  async expectHydraSource(): Promise<void> {
    await expect(this.sessionSources().filter({ hasText: /Hydra SSO/i }).first()).toBeVisible();
  }
}
