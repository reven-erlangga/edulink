import type { Page } from '@playwright/test';
import { test, expect } from '../fixtures/blood-test';
import { DEMO_ACCOUNTS, URLS } from '../../support/env';

/**
 * Unified BFF login journey for every demo role
 * (docs/auth-bff-spa-unification.md): one login at the client BFF lands on
 * the role's surface, the SPA boots from the httpOnly BFF session without a
 * second login and without any token in localStorage, refresh mints a new
 * access token from the cookie, and BFF logout kills refresh everywhere.
 */

type Surface = 'client' | 'teacher' | 'education';

const CASES: Array<{ role: string; email: string; surface: Surface }> = [
  { role: 'owner', email: DEMO_ACCOUNTS.owner, surface: 'client' },
  { role: 'admin', email: DEMO_ACCOUNTS.admin, surface: 'client' },
  { role: 'teacher', email: DEMO_ACCOUNTS.teacher, surface: 'teacher' },
  { role: 'student', email: DEMO_ACCOUNTS.student, surface: 'education' },
  { role: 'parent', email: DEMO_ACCOUNTS.parent, surface: 'education' },
];

const surfaceOrigin = (surface: Surface): string =>
  surface === 'teacher' ? URLS.teacher : surface === 'education' ? URLS.education : URLS.client;

async function bffCsrfToken(page: Page): Promise<string> {
  const res = await page.request.get(`${URLS.client}/api/auth/csrf`);
  const body = (await res.json()) as { csrfToken?: string };
  if (!body.csrfToken) throw new Error(`CSRF issuer gagal: HTTP ${res.status()}`);
  return body.csrfToken;
}

async function bffPost(page: Page, path: string, body: Record<string, unknown> = {}) {
  const csrfToken = await bffCsrfToken(page);
  return page.request.post(`${URLS.client}${path}`, {
    data: body,
    headers: { origin: URLS.client, 'x-csrf-token': csrfToken },
  });
}

test.describe('auth unified login (BFF handoff)', () => {
  for (const c of CASES) {
    test(`login sekali: ${c.role} mendarat di ${c.surface} tanpa token di storage`, async ({
      page,
      loginPage,
      appSessionPage,
    }) => {
      await test.step('mulai dari sesi bersih', async () => {
        await bffPost(page, '/api/auth/logout');
      });

      await test.step('login sekali lewat halaman bersama, mendarat di surface sesuai role', async () => {
        await loginPage.login(c.email);
        expect(new URL(page.url()).origin).toBe(surfaceOrigin(c.surface));
        expect(await appSessionPage.hasLegacyStoredToken()).toBe(false);
      });

      if (c.surface !== 'client') {
        await test.step('navigasi langsung ke root SPA langsung boot tanpa login kedua', async () => {
          await appSessionPage.openAndAssertBooted(surfaceOrigin(c.surface));
          expect(await appSessionPage.hasLegacyStoredToken()).toBe(false);
        });
      } else {
        await expect(page).not.toHaveURL(/\/auth\/login/);
      }

      await test.step('refresh terpadu lewat cookie BFF, lalu logout membunuh refresh', async () => {
        const refreshed = await bffPost(page, '/api/auth/refresh');
        expect(refreshed.status()).toBe(200);
        const body = (await refreshed.json()) as { access_token?: string };
        expect(typeof body.access_token).toBe('string');

        await bffPost(page, '/api/auth/logout');

        const afterLogout = await bffPost(page, '/api/auth/refresh');
        expect(afterLogout.status()).toBe(401);
      });
    });
  }
});
