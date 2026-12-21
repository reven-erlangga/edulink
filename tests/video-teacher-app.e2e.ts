import { test } from '@e2e-dev/web';
import { expect } from 'e2e';
import { execFileSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

/**
 * E2E halaman Video Pembelajaran di teacher app (PWA guru :4323):
 * menu Home → /videos → upload fixture → polling sampai Siap → cleanup via API.
 *
 * Autentikasi: token dari API login guru diinjeksi ke localStorage SEBELUM boot
 * (addInitScript) — pola yang sama dengan memastikan sesi Hydra valid; halaman
 * & upload-nya tetap dijalankan penuh oleh browser.
 *
 * Prasyarat: backend :8101, teacher app :4323, MinIO :9500, Lightpanda :9222, ffmpeg.
 * Jalankan: pnpm exec e2e run tests/video-teacher-app.e2e.ts
 */

const BACKEND = process.env.EDULINK_BACKEND_URL ?? 'http://localhost:8101/graphql';
const API_ORIGIN = new URL(BACKEND).origin;
const TEACHER_ORIGIN = process.env.TEACHER_APP_URL ?? 'http://localhost:4323';
const PWD = 'demo-password';
const MARK = `E2E-${Date.now()}`;

function fixtureVideo(): string {
  const out = join(tmpdir(), 'edulink-e2e-sample.mp4');
  if (!existsSync(out)) {
    execFileSync(
      'ffmpeg',
      ['-y', '-v', 'error', '-f', 'lavfi', '-i', 'testsrc=duration=8:size=640x360:rate=15',
        '-c:v', 'libx264', '-pix_fmt', 'yuv420p', out],
      { stdio: 'pipe' },
    );
  }
  return out;
}

async function gql(query: string, variables?: any, token?: string) {
  const res = await fetch(BACKEND, {
    method: 'POST',
    headers: {
      'content-type': 'application/json',
      ...(token ? { authorization: `Bearer ${token}` } : {}),
    },
    body: JSON.stringify({ query, variables }),
  });
  return res.json();
}

async function guruToken(): Promise<string> {
  const r = await gql('mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }', {
    a: { subdomain: 'demo', email: 'guru@demo.sch.id', password: PWD },
  });
  if (!r.data?.authLogin?.accessToken) throw new Error(`login guru gagal: ${JSON.stringify(r.errors)}`);
  return r.data.authLogin.accessToken;
}

async function bodyIncludes(browser: any, text: string, timeoutMs = 30_000): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const found = await browser
      .evaluate((t: string) => document.body?.innerText?.includes(t) ?? false, text)
      .catch(() => false);
    if (found) return true;
    await new Promise((r) => setTimeout(r, 1_000));
  }
  return false;
}

test('teacher app: menu Video Pembelajaran ada di Home', async ({ browser }) => {
  const token = await guruToken();
  const tokens = JSON.stringify({
    accessToken: token,
    refreshToken: '',
    expiresAt: Math.floor(Date.now() / 1000) + 840,
    tenant: 'demo',
  });
  await browser.addInitScript(`localStorage.setItem('edulink_tokens', ${JSON.stringify(tokens)})`);
  await browser.goto(`${TEACHER_ORIGIN}/`);
  const found = await bodyIncludes(browser, 'Video Pembelajaran', 20_000);
  if (!found) throw new Error('menu Video Pembelajaran tidak tampil di Home teacher app');
});

test('teacher app: guru upload video dari halaman /videos sampai Siap', async ({ browser }) => {
  const token = await guruToken();
  const tokens = JSON.stringify({
    accessToken: token,
    refreshToken: '',
    expiresAt: Math.floor(Date.now() / 1000) + 840,
    tenant: 'demo',
  });
  await browser.addInitScript(`localStorage.setItem('edulink_tokens', ${JSON.stringify(tokens)})`);
  await browser.goto(`${TEACHER_ORIGIN}/videos`);

  const title = `Video Teacher App ${MARK}`;
  await browser.locator('input[maxlength="200"]').fill(title);

  // Pilih kelas 7A Demo via DOM (selectOption Playwright tidak stabil di Lightpanda).
  const classId = await browser.evaluate(async () => {
    const sel = document.querySelector('select[aria-label="Kelas"]') as HTMLSelectElement | null;
    if (!sel) return null;
    const opt = Array.from(sel.options).find((o) => o.textContent?.trim() === '7A Demo');
    if (!opt) return null;
    sel.value = opt.value;
    sel.dispatchEvent(new Event('input', { bubbles: true }));
    sel.dispatchEvent(new Event('change', { bubbles: true }));
    return opt.value;
  });
  if (!classId) throw new Error('kelas 7A Demo tidak ada di pilihan formulir');

  await browser.locator('input[type="file"]').setInputFiles(fixtureVideo());
  await browser.locator('button.edu-btn-primary').click();

  const appeared = await bodyIncludes(browser, title, 60_000);
  if (!appeared) throw new Error(`video "${title}" tidak muncul setelah upload dari teacher app`);
  // Pastikan kartu BERTITEL UNIK ini yang berstatus Siap (bukan kartu video lain di daftar).
  const cardReady = await (async () => {
    const deadline = Date.now() + 60_000;
    while (Date.now() < deadline) {
      const ok = await browser
        .evaluate((t: string) => {
          const cards = Array.from(document.querySelectorAll('.dash-card'));
          const mine = cards.find((c) => c.textContent?.includes(t));
          return !!mine && /Siap/.test(mine.textContent ?? '') && /\d+ part × 6 dtk/.test(mine.textContent ?? '');
        }, title)
        .catch(() => false);
      if (ok) return true;
      await new Promise((r) => setTimeout(r, 1_000));
    }
    return false;
  })();
  if (!cardReady) throw new Error('kartu video hasil upload teacher app tidak mencapai status Siap + info segmen dalam 60 dtk');

  // Cleanup: hapus video uji via API sebagai guru.
  const list = await gql('query { learningVideos { id title } }', undefined, token);
  const mine = (list.data?.learningVideos ?? []).filter((x: any) => x.title === title);
  if (mine.length === 0) throw new Error('video uji tidak ditemukan via API untuk cleanup');
  for (const v of mine) {
    const del = await gql('mutation($id: ID!) { deleteLearningVideo(id: $id) }', { id: v.id }, token);
    if (del.errors) throw new Error(`cleanup gagal: ${JSON.stringify(del.errors)}`);
  }
});
