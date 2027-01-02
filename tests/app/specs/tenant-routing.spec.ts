import { test, expect } from '../fixtures/blood-test';

/**
 * Tenant routing & Hydra flow safety (Blood Browser compatible).
 * - activation forms expose no editable subdomain; a spoofed subdomain field
 *   in the POST body is ignored (tenant comes from the server Host)
 * - forgot-password never trusts a body tenant: login host without a verified
 *   login challenge is rejected, tenant host uses its own tenant
 * - Hydra login error page does not render an unverified ?tenant= name/form
 * - Hydra start on an unknown host is rejected (no demo fallback)
 * - normal tenant-host login form still works
 */
test.describe('app · tenant routing & Hydra flow safety', () => {
  test('activation page has no subdomain field and spoofed body subdomain is ignored', async ({
    tenantRoutingPage,
  }) => {
    await tenantRoutingPage.openActivateStudent();
    expect(await tenantRoutingPage.subdomainInput().count()).toBe(0);

    const csrf = await tenantRoutingPage.csrfToken();
    const res = await tenantRoutingPage.postActivateStudentWithSpoofedSubdomain(csrf);
    expect(res.status()).toBe(303);
    const location = res.headers()['location'] ?? '';
    expect(location).toContain('/auth/activate-student?error=');
    // Host tenant (demo) was used: validation reached the activation code,
    // not a tenant resolution failure.
    expect(location).not.toContain('TENANT_NOT_FOUND');
  });

  test('forgot-password ignores body tenant on login host and tenant host', async ({
    tenantRoutingPage,
  }) => {
    const loginHost = await tenantRoutingPage.postForgotJson(tenantRoutingPage.loginOrigin, {
      identifier: 'teacher@demo.sch.id',
      tenant: 'demo',
    });
    expect(loginHost.status()).toBe(400);
    expect((await loginHost.json()).reason).toBe('TENANT_NOT_FOUND');

    // Unique identifier per run: avoids the per-account reset rate-limit
    // bucket (5/15min in auth service) flaking repeated suite runs.
    const tenantHost = await tenantRoutingPage.postForgotJson(tenantRoutingPage.tenantOrigin, {
      identifier: `probe-${Date.now()}@demo.sch.id`,
      tenant: 'eviltenant',
    });
    expect(tenantHost.status()).toBe(200);
    expect((await tenantHost.json()).ok).toBe(true);
  });

  test('hydra login page with bogus challenge shows no unverified tenant form', async ({
    tenantRoutingPage,
  }) => {
    await tenantRoutingPage.openHydraLoginWithBogusChallenge();
    expect(new URL(tenantRoutingPage.page.url()).pathname).toContain('/auth/hydra/login');
    // No Hydra login form may be rendered for an unverified challenge.
    expect(await tenantRoutingPage.hydraLoginSubmit().count()).toBe(0);
    const text = await tenantRoutingPage.bodyText();
    expect(text).not.toContain('Yayasan Demo');
  });

  test('hydra start rejects unknown host and carries tenant on tenant host', async ({
    tenantRoutingPage,
  }) => {
    const unknown = await tenantRoutingPage.hydraStart(tenantRoutingPage.loginOrigin);
    expect(unknown.status()).toBe(302);
    expect(unknown.headers()['location'] ?? '').toContain('/auth/login?error=TENANT_NOT_FOUND');

    const tenant = await tenantRoutingPage.hydraStart(tenantRoutingPage.tenantOrigin);
    expect(tenant.status()).toBe(302);
    expect(tenant.headers()['location'] ?? '').toContain('tenant=demo');
  });

  test('normal login on tenant host still works', async ({ tenantRoutingPage }) => {
    await tenantRoutingPage.loginOnTenantHost();
    expect(new URL(tenantRoutingPage.page.url()).pathname).not.toMatch(/^\/auth\//);
  });
});
