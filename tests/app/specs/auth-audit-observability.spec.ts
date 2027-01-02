import { test, expect } from '../fixtures/blood-test';
import { DEMO_ACCOUNTS } from '../../support/env';

/**
 * Audit/observability browser journey (Blood Browser compatible).
 * A rejected login must increment the failure counter, a successful login
 * must establish a session, and the internal metrics surface must never echo
 * submitted identifiers or credentials.
 */
test.describe('app · auth audit & observability', () => {
  test('failed login increments auth metric and metrics stay PII-free', async ({ authAuditPage }) => {
    await authAuditPage.openLogin();

    await authAuditPage.attemptLogin(DEMO_ACCOUNTS.owner, 'wrong-password-for-audit');
    expect((await authAuditPage.errorText()).length).toBeGreaterThan(0);

    await authAuditPage.loginAsAdmin();
    expect(new URL(authAuditPage.page.url()).pathname).not.toMatch(/^\/auth\//);

    const response = await authAuditPage.metrics();
    expect(response.status()).toBe(200);
    expect(response.headers()['content-type'] ?? '').toContain('text/plain');
    const body = await response.text();

    expect(body).toMatch(/edulink_auth_login_failed_total\{reason="bad_credentials"\} [1-9]\d*/);
    expect(body).toContain('# TYPE edulink_auth_login_failed_total counter');
    expect(body).not.toContain('wrong-password-for-audit');
    expect(body).not.toContain(DEMO_ACCOUNTS.owner);
  });
});
