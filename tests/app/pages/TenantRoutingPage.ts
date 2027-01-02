import type { APIResponse } from '@playwright/test';
import { BasePage } from './BasePage';
import { DEMO_ACCOUNTS, DEMO_PASSWORD, DEMO_SUBDOMAIN, URLS } from '../../support/env';

/** Replace the hostname label of the configured client origin (demo/login). */
function withHostLabel(base: string, label: string): string {
  const u = new URL(base);
  if (u.hostname === 'localhost' || u.hostname === '127.0.0.1' || u.hostname.endsWith('.localhost')) {
    u.hostname = `${label}.localhost`;
  } else {
    u.hostname = `${label}.${u.hostname}`;
  }
  return u.origin;
}

/**
 * Tenant routing & Hydra flow-safety journeys against the client BFF.
 * Tenant authority is always the server-validated Host — never a body/form
 * subdomain, never ?tenant= without a verified Hydra challenge.
 */
export class TenantRoutingPage extends BasePage {
  readonly tenantOrigin = withHostLabel(URLS.client, DEMO_SUBDOMAIN);
  readonly loginOrigin = withHostLabel(URLS.client, 'login');

  readonly nis = () => this.page.locator('input[name="nis"]');
  readonly code = () => this.page.locator('input[name="code"]');
  readonly password = () => this.page.locator('input[name="password"]');
  readonly subdomainInput = () => this.page.locator('input[name="subdomain"]');
  readonly csrfInput = () => this.page.locator('input[name="_csrf"]');
  readonly hydraLoginSubmit = () => this.page.locator('form[action="/api/hydra/login"] button[type="submit"]');
  readonly identifier = () => this.page.locator('input[name="identifier"]');
  readonly loginSubmit = () => this.page.locator('form[action="/api/auth/login"] button[type="submit"]');

  async openActivateStudent(): Promise<void> {
    await this.goto(`${this.tenantOrigin}/auth/activate-student`);
    await this.nis().waitFor({ state: 'visible', timeout: 15_000 });
  }

  async csrfToken(): Promise<string> {
    return (await this.csrfInput().first().inputValue()).trim();
  }

  /** POST activation with a spoofed subdomain field the UI no longer sends. */
  async postActivateStudentWithSpoofedSubdomain(csrf: string): Promise<APIResponse> {
    return this.page.context().request.post(`${this.tenantOrigin}/api/auth/activate-student`, {
      maxRedirects: 0,
      headers: { origin: this.tenantOrigin },
      form: {
        _csrf: csrf,
        subdomain: 'eviltenant',
        nis: '12345',
        code: 'INVALID-CODE',
        password: 'password-baru-123',
      },
    });
  }

  /** JSON forgot-password against an explicit origin (tenant or login host). */
  async postForgotJson(origin: string, body: Record<string, unknown>): Promise<APIResponse> {
    return this.page.context().request.post(`${origin}/api/auth/forgot-password`, {
      maxRedirects: 0,
      headers: { origin, 'content-type': 'application/json' },
      data: body,
    });
  }

  async openHydraLoginWithBogusChallenge(): Promise<void> {
    await this.goto(
      `${this.loginOrigin}/auth/hydra/login?login_challenge=bogus-challenge-irama&tenant=${DEMO_SUBDOMAIN}&error=LOGIN_FAILED`,
    );
    await this.page.waitForLoadState('domcontentloaded');
  }

  async hydraStart(origin: string): Promise<APIResponse> {
    return this.page.context().request.get(`${origin}/api/auth/hydra/start?surface=client`, {
      maxRedirects: 0,
      headers: { origin },
    });
  }

  /** Normal tenant-host login form must keep working end to end. */
  async loginOnTenantHost(): Promise<void> {
    await this.goto(`${this.tenantOrigin}/auth/login`);
    await this.identifier().first().waitFor({ state: 'visible', timeout: 15_000 });
    await this.identifier().first().fill(DEMO_ACCOUNTS.owner);
    await this.password().first().fill(DEMO_PASSWORD);
    await this.loginSubmit().first().click();
    await this.page.waitForURL((url) => !url.pathname.startsWith('/auth/'), {
      timeout: 25_000,
      waitUntil: 'commit',
    });
  }
}
