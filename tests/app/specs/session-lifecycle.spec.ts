import { test, expect } from '../fixtures/test';
import { DEMO_ACCOUNTS, URLS } from '../../support/env';

/**
 * Session lifecycle legacy + Hydra:
 * - auth service maps Hydra login session id, revokes by sid, invalidates
 *   introspection cache immediately and returns RP-initiated logout URL
 * - client admin login → devices page displays session source → logout BFF
 *   redirects browser to Hydra `/oauth2/sessions/logout` (not only clear cookies)
 */
test.describe('app · session lifecycle legacy + Hydra', () => {
  test('auth service: hydra source mapping, revoke cache, revoke-all and logout SSO', async ({ api }) => {
    const first = await api.loginFull(DEMO_ACCOUNTS.teacher);
    const second = await api.loginFull(DEMO_ACCOUNTS.teacher);
    expect(first.session_id).toBeTruthy();
    expect(second.session_id).toBeTruthy();
    expect(first.session_id).not.toBe(second.session_id);

    const sessions = await api.listSessions(first.access_token);
    const firstRow = sessions.find((s) => s.id === first.session_id);
    const secondRow = sessions.find((s) => s.id === second.session_id);
    expect(firstRow?.source).toBe('hydra');
    expect(secondRow?.source).toBe('hydra');
    expect(firstRow?.hydra_session_id).toBeTruthy();
    expect(secondRow?.hydra_session_id).toBeTruthy();
    expect(firstRow?.current).toBe(true);

    // Warm cache, revoke session 2, token 2 must be inactive immediately.
    expect((await api.introspect(second.access_token)).active).toBe(true);
    await api.revokeSession(first.access_token, second.session_id!);
    expect((await api.introspect(second.access_token)).active).toBe(false);
    expect((await api.introspect(first.access_token)).active).toBe(true);

    // Revoke all keeping current: current stays active.
    await api.revokeAllSessions(first.access_token, true);
    expect((await api.introspect(first.access_token)).active).toBe(true);

    // RP-initiated logout returns Hydra logout URL with id_token_hint + post_logout_redirect_uri.
    const logout = await api.logout({
      accessToken: first.access_token,
      refreshToken: first.refresh_token,
      idTokenHint: first.id_token,
      postLogoutRedirectUri: `${URLS.client}/auth/login`,
    });
    expect(logout.logout_url ?? '').toContain('/oauth2/sessions/logout?');
    expect(logout.logout_url ?? '').toContain('id_token_hint=');
    expect(logout.logout_url ?? '').toContain('post_logout_redirect_uri=');
    expect((await api.introspect(first.access_token)).active).toBe(false);
  });

  test('client: admin login shows Hydra source on devices and logout redirects to Hydra RP logout', async ({
    page,
    loginPage,
    devicesPage,
  }) => {
    await loginPage.loginAsAdmin();
    await devicesPage.open();
    await devicesPage.expectHydraSource();
    expect(await devicesPage.sourceLabels()).toContain('Hydra SSO');

    const csrfToken = (await page.context().cookies()).find((c) => c.name === 'edulink_csrf')?.value ?? '';
    expect(csrfToken).toBeTruthy();
    const logoutRes = await page.context().request.post(`${URLS.client}/api/auth/logout`, {
      maxRedirects: 0,
      headers: { origin: URLS.client, 'x-csrf-token': csrfToken },
    });
    expect(logoutRes.status()).toBe(303);
    expect(logoutRes.headers()['location'] ?? '').toContain('/oauth2/sessions/logout');
  });
});
