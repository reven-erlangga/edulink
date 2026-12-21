import { test } from '@e2e-dev/web';
import { expect } from 'e2e';

/**
 * E2E persistensi posisi scroll sidebar admin:
 * scroll sidebar → klik item menu (navigasi ClientRouter) → posisi TIDAK kembali ke atas.
 *
 * Login owner lewat formulir UI client (cookie sesi), seperti flow nyata.
 * Prasyarat: backend :8101, web client :4321, Lightpanda :9222.
 * Jalankan: pnpm exec e2e run tests/sidebar-scroll.e2e.ts
 */

const PWD = 'demo-password';

async function loginOwnerUi(browser: any): Promise<void> {
  await browser.goto('/auth/login');
  await browser.locator('input[name="identifier"]').fill('owner@demo.sch.id');
  await browser.locator('input[name="password"]').fill(PWD);
  await browser.locator('button[type="submit"]').click();
  await new Promise((r) => setTimeout(r, 2_500));
}

test('posisi scroll sidebar bertahan setelah klik menu (tidak reset ke atas)', async ({ browser }) => {
  await loginOwnerUi(browser);
  await browser.goto('/');

  // Tunggu OverlayScrollbars terpasang (viewport .os-viewport) dan bisa di-scroll.
  const prepared = await browser.evaluate(async () => {
    // Viewport asli OverlayScrollbars; di Lightpanda instance OS bisa gagal
    // terpasang → fallback ke <nav> scrollable bawaan (perilaku ScrollArea sama).
    const aside = document.querySelector('aside');
    const candidates = [
      aside?.querySelector('.os-viewport') as HTMLElement | null,
      aside?.querySelector('nav') as HTMLElement | null,
    ].filter(Boolean) as HTMLElement[];
    const vp = candidates.find((el) => el.scrollHeight > el.clientHeight + 40) ?? candidates[0] ?? null;
    if (!vp) return { ok: false, reason: 'no-viewport' };
    // Buka semua section yang bisa di-collapse agar konten pasti lebih tinggi dari viewport.
    if (aside) {
      const toggles = Array.from(aside.querySelectorAll('button')).filter((b) =>
        /Sekolah|Keuangan|Pengaturan|Schools|Finance|Settings/.test(b.textContent || ''),
      );
      for (const b of toggles) (b as HTMLElement).click();
    }
    await new Promise((r) => setTimeout(r, 600));
    const max = vp.scrollHeight - vp.clientHeight;
    vp.scrollTop = Math.max(80, Math.floor(max / 2));
    vp.dispatchEvent(new Event('scroll', { bubbles: true }));
    await new Promise((r) => setTimeout(r, 400));
    return {
      ok: true,
      max,
      afterSet: vp.scrollTop,
      saved: Number(localStorage.getItem('edulink:sidebar-scroll') || 0),
    };
  });
  if (!prepared.ok) throw new Error(`viewport sidebar tidak siap: ${JSON.stringify(prepared)}`);
  if (!(prepared.afterSet > 40)) throw new Error(`tidak bisa men-scroll sidebar (max=${prepared.max}, afterSet=${prepared.afterSet})`);
  if (!(prepared.saved > 40)) {
    const diag = await browser.evaluate(() => {
      const aside = document.querySelector('aside');
      const nav = aside?.querySelector('nav') as HTMLElement | null;
      const osv = aside?.querySelector('.os-viewport') as HTMLElement | null;
      return {
        asideCount: document.querySelectorAll('aside').length,
        hasOsViewport: !!osv,
        navScrollTop: nav?.scrollTop ?? null,
        osvScrollTop: osv?.scrollTop ?? null,
        navClass: (nav?.className ?? '').slice(0, 80),
        lsRaw: localStorage.getItem('edulink:sidebar-scroll'),
      };
    });
    throw new Error(`posisi scroll tidak tersimpan (saved=${prepared.saved}) diag=${JSON.stringify(diag)}`);
  }

  // Klik item menu sidebar (link nyata) → navigasi client-router.
  const clicked = await browser.evaluate(() => {
    const a = Array.from(document.querySelectorAll('aside a')).find((x) =>
      (x.getAttribute('href') || '').includes('/settings/config'),
    ) as HTMLElement | null;
    if (!a) return false;
    a.click();
    return true;
  });
  if (!clicked) throw new Error('link menu /settings/config tidak ditemukan di sidebar');
  await browser.waitForURL(/\/settings\/config/, { timeout: 15_000 }).catch(() => undefined);
  await new Promise((r) => setTimeout(r, 2_000));

  const restored = await browser.evaluate(() => {
    const aside = document.querySelector('aside');
    const vp = (aside?.querySelector('.os-viewport') ?? aside?.querySelector('nav')) as HTMLElement | null;
    return vp ? vp.scrollTop : -1;
  });
  if (!(restored > 40)) {
    throw new Error(`posisi scroll sidebar reset ke atas setelah navigasi (scrollTop=${restored}, tersimpan=${prepared.saved})`);
  }
});
