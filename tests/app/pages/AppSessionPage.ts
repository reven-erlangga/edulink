import { BasePage } from './BasePage';

/**
 * Page object for a booted teacher/education SPA surface (unified BFF auth,
 * docs/auth-bff-spa-unification.md): the app shell mounts from the httpOnly
 * BFF session without a second login, and no token is persisted in
 * localStorage.
 */
export class AppSessionPage extends BasePage {
  /** Open the SPA root and wait until Framework7 has mounted into #app. */
  async openAndAssertBooted(origin: string): Promise<void> {
    await this.goto(`${origin}/`);
    await this.page.waitForFunction(
      () => {
        const app = document.getElementById('app');
        return !!app && app.childElementCount > 0 && window.location.pathname === '/';
      },
      undefined,
      { timeout: 30_000 },
    );
  }

  /** True bila token sesi lama masih tertinggal di localStorage (harus selalu false). */
  async hasLegacyStoredToken(): Promise<boolean> {
    // Redirect chain login (BFF → surface) bisa masih berjalan saat evaluate
    // pertama: tunggu konteks stabil beberapa kali sebelum menyerah.
    let lastError: unknown = null;
    for (let attempt = 0; attempt < 6; attempt++) {
      try {
        return await this.page.evaluate(() => {
          try {
            return localStorage.getItem('edulink_tokens') !== null;
          } catch {
            return false;
          }
        });
      } catch (err) {
        lastError = err;
        await this.page.waitForTimeout(500);
      }
    }
    throw lastError;
  }
}
