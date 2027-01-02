import { test, expect } from '../fixtures/blood-test';
import { LoginPage } from '../pages/LoginPage';
import { URLS } from '../../support/env';

/**
 * Refresh race / concurrency safety (BFF middleware, Hydra path):
 * - login nyata lewat UI (Blood Browser bila BLOOD_BROWSER_CDP_URL di-set,
 *   selain itu Chromium Playwright) — cookie sesi Hydra asli;
 * - access token dibuat kedaluwarsa dengan refresh token yang sama;
 * - 8 request paralel membawa cookie basi yang sama persis: semuanya harus
 *   bertahan (tanpa redirect login / cookie sesi dihapus), rotasi terjadi
 *   satu kali (RT baru yang sama di semua respons yang memutar), dan RT
 *   baru tetap bisa dipakai membuka halaman;
 * - setelah grace window, pemakaian ulang RT lama harus terdeteksi:
 *   BFF menolak dan membersihkan cookie sesi.
 *
 * Server grace diatur REFRESH_GRACE_MS (default 10000); test membaca
 * E2E_REFRESH_GRACE_MS dengan default yang sama untuk menunggu lewat grace.
 */
const GRACE_MS = Number(process.env.E2E_REFRESH_GRACE_MS ?? 10_000);
const TARGET_PATH = '/settings/profile';

function expiredJwt(): string {
  const payload = Buffer.from(JSON.stringify({ exp: Math.floor(Date.now() / 1000) - 60 })).toString('base64url');
  return `eyJhbGciOiJub25lIThe.${payload}.sig`;
}

test.describe('app · refresh race safety (BFF + Hydra)', () => {
  test('refresh paralel tidak memicu revoke massal; reuse pasca-grace terdeteksi', async ({ bloodPage }) => {
    test.setTimeout(180_000);
    const loginPage = new LoginPage(bloodPage);
    await loginPage.loginAsAdmin();

    const context = bloodPage.context();
    const cookies = await context.cookies(URLS.client);
    const byName = new Map(cookies.map((c) => [c.name, c.value]));
    expect(byName.get('edulink_auth_src'), 'sesi UI harus Hydra').toBe('hydra');
    const oldRt = byName.get('edulink_rt');
    expect(oldRt, 'refresh cookie harus ada setelah login').toBeTruthy();
    const domain = cookies.find((c) => c.name === 'edulink_rt')!.domain;

    // Snapshot cookie basi: AT + exp kedaluwarsa, RT apa adanya.
    const stale = new Map(byName);
    stale.set('edulink_at', expiredJwt());
    stale.set('edulink_hydra_exp', '1');
    const staleHeader = [...stale.entries()].map(([k, v]) => `${k}=${v}`).join('; ');

    const responses = await Promise.all(
      Array.from({ length: 8 }, () =>
        context.request.get(`${URLS.client}${TARGET_PATH}`, {
          headers: { cookie: staleHeader, accept: 'text/html' },
          maxRedirects: 0,
        }),
      ),
    );

    const rotatedRts = new Set<string>();
    const rotatedAts = new Set<string>();
    for (const [i, res] of responses.entries()) {
      const location = res.headers()['location'] ?? '';
      expect(location, `request ${i} tidak boleh diarahkan ke login`).not.toContain('/auth/login');
      expect([401, 403], `request ${i} status`).not.toContain(res.status());
      for (const h of res.headersArray()) {
        if (h.name.toLowerCase() === 'set-cookie' && h.value.startsWith('edulink_rt=')) {
          const value = h.value.slice('edulink_rt='.length).split(';')[0];
          if (value) rotatedRts.add(value);
        }
        if (h.name.toLowerCase() === 'set-cookie' && h.value.startsWith('edulink_at=')) {
          const value = h.value.slice('edulink_at='.length).split(';')[0];
          if (value) rotatedAts.add(value);
        }
      }
    }
    expect(rotatedRts.size, 'rotasi paralel harus menghasilkan tepat SATU RT baru').toBe(1);
    const newRt = [...rotatedRts][0]!;
    expect(newRt).not.toBe(oldRt);
    expect(rotatedAts.size, 'rotasi paralel harus menghasilkan tepat SATU AT baru').toBe(1);
    const newAt = [...rotatedAts][0]!;

    // Sesi tetap hidup dengan RT hasil rotasi.
    await context.addCookies(
      cookies
        .filter((c) => c.name !== 'edulink_at' && c.name !== 'edulink_hydra_exp' && c.name !== 'edulink_rt')
        .concat([
          { name: 'edulink_rt', value: newRt, domain: domain, path: '/', httpOnly: true },
          { name: 'edulink_at', value: newAt, domain: domain, path: '/', httpOnly: true },
          { name: 'edulink_hydra_exp', value: String(Math.floor(Date.now() / 1000) + 900), domain: domain, path: '/', httpOnly: true },
        ]),
    );
    await bloodPage.goto(`${URLS.client}${TARGET_PATH}`);
    await expect(bloodPage).not.toHaveURL(/\/auth\/login/);

    // Reuse pasca-grace: RT lama dipresentasikan lagi -> ditolak BFF,
    // cookie sesi dibersihkan (deteksi reuse di Hydra tetap bekerja).
    await bloodPage.waitForTimeout(GRACE_MS + 1_500);
    await context.addCookies(
      cookies
        .filter((c) => c.name !== 'edulink_at' && c.name !== 'edulink_hydra_exp')
        .concat([{ name: 'edulink_at', value: expiredJwt(), domain: domain, path: '/', httpOnly: true }]),
    );
    const reuseRes = await context.request.get(`${URLS.client}${TARGET_PATH}`, {
      maxRedirects: 0,
      headers: { accept: 'text/html' },
    });
    const cleared = reuseRes
      .headersArray()
      .some((h) => h.name.toLowerCase() === 'set-cookie' && /^edulink_rt=($|;)/.test(h.value));
    const location = reuseRes.headers()['location'] ?? '';
    expect(
      cleared || location.includes('/auth/login') || reuseRes.status() === 401,
      'reuse RT lama pasca-grace harus ditolak/dibersihkan BFF',
    ).toBeTruthy();
  });
});
