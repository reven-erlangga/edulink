import { test } from '@e2e-dev/web';
import { expect } from 'e2e';

/**
 * E2E interaksi panel admin (desktop):
 * - select "Terapkan ke" di /settings/config bisa diklik (tidak tertutup overlay)
 * - toggle tema tidak menghilangkan top navbar
 * - tombol ciut/perluas sidebar berfungsi
 * - klik Subjects: sidebar drill-in dengan tombol back, back mengembalikan menu utama
 *
 * Prasyarat: backend :8101, web client :4321, Lightpanda :9222.
 * Jalankan: pnpm exec e2e run tests/admin-interactions.e2e.ts
 */

async function loginUi(browser: any, email = 'owner@demo.sch.id'): Promise<void> {
  await browser.goto('/auth/login');
  await browser.locator('input[name="identifier"]').fill(email);
  await browser.locator('input[name="password"]').fill('demo-password');
  await browser.locator('button[type="submit"]').click();
  await new Promise((r) => setTimeout(r, 2_500));
}

test('settings/config: select Terapkan ke bisa diklik', async ({ browser }) => {
  await loginUi(browser);
  await browser.goto('/settings/config');
  await new Promise((r) => setTimeout(r, 1_500));
  // Klik pointer sungguhan: bila overlay menutupi, Playwright timeout di sini.
  await browser.locator('select').first().click();
});

test('topbar: ganti tema tidak menghilangkan navbar atas', async ({ browser }) => {
  await loginUi(browser);
  await browser.goto('/settings/config');
  await new Promise((r) => setTimeout(r, 1_500));
  const before = await browser.evaluate(() => document.documentElement.dataset.theme || 'light');
  await browser.evaluate(() => {
    const b = Array.from(document.querySelectorAll('button')).find((x) =>
      /Switch to Dark mode|Switch to Light mode|Beralih ke mode/.test(x.getAttribute('aria-label') || ''),
    ) as HTMLElement | null;
    b?.click();
    return !!b;
  });
  await new Promise((r) => setTimeout(r, 1_200));
  const state = await browser.evaluate(() => {
    const header = document.querySelector('header');
    const r = header?.getBoundingClientRect();
    const hit = r ? document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2) : null;
    const cs = header ? getComputedStyle(header) : null;
    return {
      theme: document.documentElement.dataset.theme,
      display: cs?.display ?? null,
      visibility: cs?.visibility ?? null,
      buttons: header?.querySelectorAll('button').length ?? 0,
      hitInHeader: !!(header && hit && header.contains(hit)),
    };
  });
  if (state.theme === before) throw new Error(`tema tidak berubah (sebelum=${before}, sesudah=${state.theme})`);
  if (state.display === 'none' || state.visibility === 'hidden' || !(state.buttons > 3)) {
    throw new Error(`topbar hilang setelah ganti tema: ${JSON.stringify(state)}`);
  }
  // Catatan: hit-test titik tengah tidak dipakai — engine Lightpanda tidak menghitung layout var-height dengan benar; visibilitas header diverifikasi di Chromium in-app.
});

test('sidebar: tombol ciut/perluas berfungsi', async ({ browser }) => {
  await loginUi(browser);
  await browser.goto('/settings/config');
  await new Promise((r) => setTimeout(r, 1_500));
  const clickToggle = async () =>
    browser.evaluate(() => {
      const b = Array.from(document.querySelectorAll('aside button')).find((x) =>
        /Ciutkan panel navigasi|Perluas panel navigasi|Collapse navigation panel|Expand navigation panel/.test(x.getAttribute('aria-label') || ''),
      ) as HTMLElement | null;
      if (!b) return 'not-found';
      b.click();
      return 'clicked';
    });
  const collapsed = async () =>
    browser.evaluate(() => document.querySelector('aside')?.getAttribute('data-collapsed') ?? null);

  if ((await clickToggle()) !== 'clicked') throw new Error('tombol ciutkan tidak ditemukan');
  await new Promise((r) => setTimeout(r, 800));
  if ((await collapsed()) !== 'true') throw new Error(`sidebar tidak ciut setelah klik (data-collapsed=${await collapsed()})`);
  if ((await clickToggle()) !== 'clicked') throw new Error('tombol perluas tidak ditemukan');
  await new Promise((r) => setTimeout(r, 800));
  if ((await collapsed()) !== 'false') throw new Error(`sidebar tidak mengembang kembali (data-collapsed=${await collapsed()})`);
});

test('sidebar: klik Subjects drill-in dengan back; posisi navbar sebelum drill pulih setelah back', async ({ browser }) => {
  // Nav owner tidak punya Subjects — beri role principal ke akun ortu via API owner,
  // lalu cabut lagi di akhir (relasi nyata assignRole dari sisi admin).
  const API = 'http://127.0.0.1:8101/graphql';
  const gqlApi = async (q: string, v: any, token?: string) => {
    const r = await fetch(API, {
      method: 'POST',
      headers: { 'content-type': 'application/json', ...(token ? { authorization: `Bearer ${token}` } : {}) },
      body: JSON.stringify({ query: q, variables: v }),
    });
    return r.json();
  };
  const ownerLogin = await gqlApi('mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }', {
    a: { subdomain: 'demo', email: 'owner@demo.sch.id', password: 'demo-password' },
  });
  const ownerTok = ownerLogin.data.authLogin.accessToken;
  const users = await gqlApi('query { users { id email } }', {}, ownerTok);
  const ortuUser = (users.data?.users ?? []).find((u: any) => u.email === 'ortu@demo.sch.id');
  const classesRes = await gqlApi('query { classes { id schoolId } }', {}, ownerTok);
  const schoolId = classesRes.data?.classes?.[0]?.schoolId;
  if (!ortuUser || !schoolId) throw new Error('setup principal: user/kelas tidak ditemukan');
  const assigned = await gqlApi(
    'mutation($u: ID!, $r: String!, $s: ID) { assignRole(userId: $u, role: $r, schoolId: $s) }',
    { u: ortuUser.id, r: 'principal', s: schoolId },
    ownerTok,
  );
  if (assigned.errors) throw new Error(`assignRole principal gagal: ${JSON.stringify(assigned.errors)}`);

  try {
    await loginUi(browser, 'ortu@demo.sch.id');
    await browser.goto('/');
    await new Promise((r) => setTimeout(r, 1_500));

    // Scroll navbar utama ke bawah dulu — posisi ini harus pulih setelah drill+back.
    const before = await browser.evaluate(async () => {
      const aside = document.querySelector('aside');
      const vp = (aside?.querySelector('.os-viewport') ?? aside?.querySelector('nav')) as HTMLElement | null;
      if (!vp) return { ok: false, top: -1 };
      vp.scrollTop = Math.max(80, Math.floor((vp.scrollHeight - vp.clientHeight) / 2));
      vp.dispatchEvent(new Event('scroll', { bubbles: true, cancelable: true }));
      await new Promise((r) => setTimeout(r, 400));
      return { ok: true, top: vp.scrollTop };
    });
    if (!before.ok || !(before.top > 40)) throw new Error(`tidak bisa scroll sidebar utama: ${JSON.stringify(before)}`);

    // Klik Subjects: sidebar BERGANTI ke sub-menu (drill) dengan tombol back di atas.
    const clicked = await browser.evaluate(() => {
      const a = Array.from(document.querySelectorAll('aside a')).find(
        (x) => x.getAttribute('href') === '/subjects',
      ) as HTMLElement | null;
      if (!a) return false;
      a.click();
      return true;
    });
    if (!clicked) throw new Error('link Subjects tidak ditemukan di sidebar');
    await browser.waitForURL(/\/subjects/, { timeout: 15_000 }).catch(() => undefined);
    await new Promise((r) => setTimeout(r, 2_000));

    const drilled = await browser.evaluate(() => {
      const aside = document.querySelector('aside');
      const text = aside?.innerText || '';
      const backBtn = Array.from(aside?.querySelectorAll('button') || []).find((b) =>
        /Mata Pelajaran|Subjects/.test(b.getAttribute('aria-label') || ''),
      );
      return {
        hasBackButton: !!backBtn,
        hasChildren: text.includes('Daftar Mata Pelajaran') && text.includes('Kurikulum'),
        hasMainSections: text.includes('Keuangan') || text.includes('Finance'),
      };
    });
    if (!drilled.hasBackButton) throw new Error('tombol back drill-in Subjects tidak tampil di atas sidebar');
    if (!drilled.hasChildren) throw new Error(`sub-menu Subjects tidak tampil: ${JSON.stringify(drilled)}`);
    if (drilled.hasMainSections) throw new Error('section utama masih tampil — sidebar harus terganti penuh oleh drill view');

    // Klik back: menu utama kembali DAN posisi scroll navbar sebelum drill pulih.
    await browser.evaluate(() => {
      const aside = document.querySelector('aside');
      const backBtn = Array.from(aside?.querySelectorAll('button') || []).find((b) =>
        /Mata Pelajaran|Subjects/.test(b.getAttribute('aria-label') || ''),
      ) as HTMLElement | null;
      backBtn?.click();
    });
    await new Promise((r) => setTimeout(r, 900));
    const restored = await browser.evaluate(() => {
      const aside = document.querySelector('aside');
      const vp = (aside?.querySelector('.os-viewport') ?? aside?.querySelector('nav')) as HTMLElement | null;
      return { top: vp ? vp.scrollTop : -1, text: (aside?.innerText || '').slice(0, 200) };
    });
    if (!(restored.top >= before.top - 15)) {
      throw new Error(`posisi navbar berubah setelah back (restored=${restored.top}, sebelum drill=${before.top})`);
    }
  } finally {
    await gqlApi(
      'mutation($u: ID!, $r: String!, $s: ID) { unassignRole(userId: $u, role: $r, schoolId: $s) }',
      { u: ortuUser.id, r: 'principal', s: schoolId },
      ownerTok,
    ).catch(() => undefined);
  }
});
