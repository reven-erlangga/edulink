import { test, expect } from '../fixtures/blood-test';
import { URLS } from '../../support/env';

/**
 * Cookie, CSRF & browser hardening journeys (Blood Browser compatible).
 * Covers:
 * - login page issues a CSRF cookie + form token, normal login form still works
 * - session/CSRF cookies use httpOnly + SameSite=Lax (+ secure when HTTPS)
 * - cross-origin auth POST is rejected with ORIGIN_INVALID and no-store
 * - state-changing auth via GET is rejected with 405
 * - cookie-session logout requires the CSRF token; valid token still logs out
 */
test.describe('app · auth cookie, CSRF & browser hardening', () => {
  test('login form carries CSRF token, cookie attributes are hardened and login works', async ({
    authHardeningPage,
  }) => {
    await authHardeningPage.openLogin();
    const token = await authHardeningPage.csrfToken();
    expect(token.length).toBeGreaterThanOrEqual(32);

    const csrfCookie = await authHardeningPage.cookie('edulink_csrf');
    expect(csrfCookie?.value).toBe(token);
    expect(csrfCookie?.httpOnly).toBe(true);
    expect(csrfCookie?.sameSite).toBe('Lax');
    expect(csrfCookie?.secure).toBe(URLS.client.startsWith('https://'));

    await authHardeningPage.loginAsAdmin();
    expect(new URL(authHardeningPage.page.url()).pathname).not.toMatch(/^\/auth\//);

    const accessCookie = await authHardeningPage.cookie('edulink_at');
    expect(accessCookie?.httpOnly).toBe(true);
    expect(accessCookie?.sameSite).toBe('Lax');
    expect(accessCookie?.secure).toBe(URLS.client.startsWith('https://'));
  });

  test('cross-origin auth POST is rejected and auth responses are no-store', async ({
    authHardeningPage,
  }) => {
    await authHardeningPage.openLogin();

    const crossOrigin = await authHardeningPage.attemptCrossOriginLogin('https://evil.example');
    expect(crossOrigin.status()).toBe(403);
    expect(crossOrigin.headers()['cache-control'] ?? '').toContain('no-store');
    expect((await crossOrigin.json()).reason).toBe('ORIGIN_INVALID');

    const getLogout = await authHardeningPage.attemptGetLogout();
    expect(getLogout.status()).toBe(405);
    expect(getLogout.headers()['cache-control'] ?? '').toContain('no-store');
    expect((await getLogout.json()).reason).toBe('METHOD_NOT_ALLOWED');
  });

  test('cookie-session logout requires CSRF token and succeeds with a valid token', async ({
    authHardeningPage,
  }) => {
    await authHardeningPage.openLogin();
    await authHardeningPage.loginAsAdmin();

    const withoutCsrf = await authHardeningPage.attemptLogoutWithoutCsrf(URLS.client);
    expect(withoutCsrf.status()).toBe(403);
    expect(withoutCsrf.headers()['cache-control'] ?? '').toContain('no-store');
    expect((await withoutCsrf.json()).reason).toBe('CSRF_INVALID');

    const csrfCookie = await authHardeningPage.cookie('edulink_csrf');
    expect(csrfCookie?.value).toBeTruthy();
    const logout = await authHardeningPage.logoutWithCsrf(URLS.client, csrfCookie?.value ?? '');
    expect(logout.status()).toBe(303);
    expect(logout.headers()['cache-control'] ?? '').toContain('no-store');
  });
});
