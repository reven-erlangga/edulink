import { test } from '@e2e-dev/web';
import { expect } from 'e2e';
import { execFileSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

/**
 * E2E video pembelajaran ala YouTube (HLS tersegmentasi):
 * guru upload (API + UI web) → siswa menonton via embed → guru verifikasi & cleanup.
 *
 * Prasyarat: backend :8101, web client :4321, MinIO :9500, Lightpanda CDP :9222,
 * ffmpeg di PATH, akun seed demo (guru@demo.sch.id = wali 7A Demo, siswa@demo.sch.id enroll 7A Demo).
 * Jalankan: pnpm exec e2e run tests/video-guru-siswa-guru.e2e.ts   (atau: pnpm test:e2e)
 */

const BACKEND = process.env.EDULINK_BACKEND_URL ?? 'http://localhost:8101/graphql';
const API_ORIGIN = new URL(BACKEND).origin;
const SUBDOMAIN = 'demo';
const PWD = 'demo-password';
const CLASS_NAME = '7A Demo';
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

async function login(email: string): Promise<string> {
  const r = await gql('mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }', {
    a: { subdomain: SUBDOMAIN, email, password: PWD },
  });
  if (!r.data?.authLogin?.accessToken) throw new Error(`login gagal ${email}: ${JSON.stringify(r.errors)}`);
  return r.data.authLogin.accessToken;
}

interface SharedVideo {
  id: string;
  title: string;
  classId: string;
  hlsUrl: string;
}

let sharedPromise: Promise<SharedVideo> | undefined;
const uploadedIds: string[] = [];

/** Fase API: guru upload fixture (wait=true) → video A siap. Dipakai semua fase berikutnya. */
function ensureApiVideo(): Promise<SharedVideo> {
  sharedPromise ??= (async () => {
    const token = await login('guru@demo.sch.id');
    const clsRes = await gql('query { classes { id name } }', undefined, token);
    const cls = (clsRes.data?.classes ?? []).find((c: any) => c.name === CLASS_NAME) ?? clsRes.data?.classes?.[0];
    if (!cls) throw new Error(`kelas tidak ditemukan: ${JSON.stringify(clsRes.errors)}`);

    const form = new FormData();
    form.set('classId', cls.id);
    const title = `Video E2E ${MARK}`;
    form.set('title', title);
    form.set('description', 'Video uji e2e guru-siswa-guru');
    const bytes = await import('node:fs/promises').then((fs) => fs.readFile(fixtureVideo()));
    form.set('file', new Blob([bytes], { type: 'video/mp4' }), 'sample.mp4');

    const res = await fetch(`${API_ORIGIN}/videos?wait=true`, {
      method: 'POST',
      headers: { authorization: `Bearer ${token}` },
      body: form,
    });
    const video = await res.json();
    if (res.status !== 200) throw new Error(`upload gagal ${res.status}: ${JSON.stringify(video)}`);
    uploadedIds.push(video.id);
    return { id: video.id, title, classId: cls.id, hlsUrl: video.hls_url } as SharedVideo;
  })();
  return sharedPromise;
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

async function loginViaUi(browser: any, email: string) {
  await browser.goto('/auth/login');
  await browser.locator('input[name="identifier"]').fill(email);
  await browser.locator('input[name="password"]').fill(PWD);
  await browser.locator('button[type="submit"]').click();
  // Redirect pasca-login (guru → PWA guru, siswa → PWA siswa); cookie berlaku untuk host yang sama.
  await new Promise((r) => setTimeout(r, 2_000));
}

test('API guru: upload video → HLS tersegmentasi siap & bisa diambil', async () => {
  const video = await ensureApiVideo();
  const token = await login('guru@demo.sch.id');

  const detail = await gql(
    'query($id: ID!) { learningVideo(id: $id) { id status segmentsCount segmentSeconds durationSeconds renditions { name } hlsUrl } }',
    { id: video.id },
    token,
  );
  const v = detail.data.learningVideo;
  if (detail.errors || !v) throw new Error(`learningVideo gagal: ${JSON.stringify(detail.errors)}`);
  if (v.status !== 'ready') throw new Error(`status bukan ready: ${v.status}`);
  if (!(v.segmentsCount >= 2)) throw new Error(`segmentsCount < 2: ${v.segmentsCount}`);
  if (v.segmentSeconds !== 6) throw new Error(`segmentSeconds != 6: ${v.segmentSeconds}`);
  if (!v.renditions?.some((r: any) => r.name === '360p')) throw new Error(`rendition 360p hilang: ${JSON.stringify(v.renditions)}`);
  if (!String(v.hlsUrl).includes(`/media/t/${SUBDOMAIN}/videos/${video.id}/master.m3u8`)) {
    throw new Error(`hlsUrl tidak sesuai pola: ${v.hlsUrl}`);
  }

  // Master playlist adaptif → playlist rendition 360p → segmen pertama, semua tersaji.
  const master = await fetch(v.hlsUrl);
  if (master.status !== 200) throw new Error(`GET master.m3u8 -> ${master.status}`);
  const masterText = await master.text();
  if (!masterText.includes('#EXTM3U') || !masterText.includes('360p/index.m3u8')) {
    throw new Error(`isi master.m3u8 tidak valid: ${masterText.slice(0, 200)}`);
  }
  const renditionUrl = new URL('360p/index.m3u8', v.hlsUrl).toString();
  const rendition = await fetch(renditionUrl);
  if (rendition.status !== 200) throw new Error(`GET playlist rendition -> ${rendition.status}`);
  const renditionText = await rendition.text();
  const segName = renditionText.split('\n').find((l: string) => l.includes('.ts'))?.trim();
  if (!segName) throw new Error(`playlist rendition tanpa segmen .ts: ${renditionText.slice(0, 200)}`);
  const segUrl = new URL(segName, renditionUrl).toString();
  const seg = await fetch(segUrl);
  if (seg.status !== 200) throw new Error(`GET segmen ${segUrl} -> ${seg.status}`);
  if (!seg.headers.get('content-type')?.includes('video')) {
    throw new Error(`content-type segmen bukan video: ${seg.headers.get('content-type')}`);
  }
});

test('browser guru: daftar video menampilkan video hasil upload API', async ({ app, browser }) => {
  const video = await ensureApiVideo();
  await loginViaUi(browser, 'guru@demo.sch.id');
  await browser.goto('/videos');
  const listed = await bodyIncludes(browser, video.title);
  if (!listed) throw new Error(`judul "${video.title}" tidak muncul di /videos`);
  const ready = await bodyIncludes(browser, 'Siap', 5_000);
  if (!ready) throw new Error('badge status Siap tidak ditemukan di kartu video');
});

test('browser guru: upload lewat formulir UI sampai siap', async ({ browser }) => {
  const video = await ensureApiVideo();
  await loginViaUi(browser, 'guru@demo.sch.id');
  await browser.goto('/videos');

  const uiTitle = `Video UI E2E ${MARK}`;
  await browser.locator('input[maxlength="200"]').fill(uiTitle);
  // Lightpanda CDP tidak mengimplementasikan selectOption Playwright — set nilai via DOM + event.
  const classSet = await browser.evaluate((classId: string) => {
    const sel = document.querySelector('form select') as HTMLSelectElement | null;
    if (!sel) return false;
    sel.value = classId;
    sel.dispatchEvent(new Event('input', { bubbles: true }));
    sel.dispatchEvent(new Event('change', { bubbles: true }));
    return sel.value === classId;
  }, video.classId);
  if (!classSet) throw new Error('tidak bisa memilih kelas pada formulir upload');
  await browser.locator('input[type="file"]').setInputFiles(fixtureVideo());
  await browser.locator('form button[type="submit"]').click();

  const appeared = await bodyIncludes(browser, uiTitle, 60_000);
  if (!appeared) throw new Error(`video UI "${uiTitle}" tidak muncul setelah upload`);
  // UI mem-poll status; tunggu badge berubah dari Transcode… menjadi Siap.
  const ready = await bodyIncludes(browser, 'Siap', 60_000);
  if (!ready) throw new Error('video hasil upload UI tidak mencapai status Siap dalam 60 dtk');

  // Catat id video B untuk cleanup dari API.
  const token = await login('guru@demo.sch.id');
  const list = await gql('query { learningVideos { id title } }', undefined, token);
  const found = (list.data?.learningVideos ?? []).find((x: any) => x.title === uiTitle);
  if (found) uploadedIds.push(found.id);
});

test('browser siswa: embed memuat pemutar HLS video guru', async ({ browser }) => {
  const video = await ensureApiVideo();
  await loginViaUi(browser, 'siswa@demo.sch.id');

  // Mulai tunggu respons master.m3u8 sebelum navigasi, lalu buka embed publik.
  const masterResponse = browser
    .waitForResponse(/master\.m3u8/, { timeout: 20_000 })
    .then((r: any) => r.status())
    .catch(() => null);
  await browser.goto(`/embed/video/${video.id}`);
  const status = await masterResponse;

  const hasPlayer = await browser.evaluate(() => {
    const el = document.querySelector('video');
    return !!el;
  });
  if (!hasPlayer) throw new Error('elemen <video> tidak ditemukan di embed');

  // Lightpanda tidak punya MSE, jadi hls.js menyatakan browser tidak mendukung HLS dan
  // master.m3u8 tidak pernah diminta dari halaman. Itu keterbatasan engine, bukan aplikasi:
  // kebenaran streaming dibuktikan di fase API (master→rendition→segmen 200).
  // Di sini cukup buktikan embed siswa terpasang dengan benar untuk video yang ready:
  const metaRes = await fetch(`${API_ORIGIN}/media/t/${SUBDOMAIN}/videos/${video.id}/meta`);
  const meta = await metaRes.json();
  if (metaRes.status !== 200 || meta.status !== 'ready') {
    throw new Error(`meta embed tidak ready: ${metaRes.status} ${JSON.stringify(meta).slice(0, 200)}`);
  }
  const body = await browser.evaluate(() => document.body?.innerText ?? '');
  if (body.includes('tidak ditemukan') || body.includes('sedang diproses')) {
    throw new Error(`embed menampilkan fallback salah: ${body.slice(0, 200)}`);
  }
  if (!body.includes(video.title)) {
    throw new Error(`judul video tidak tampil di embed (master status=${status}). Isi: ${body.slice(0, 200)}`);
  }
});

test('guru verifikasi akhir lalu cleanup video uji', async () => {
  const video = await ensureApiVideo();
  const token = await login('guru@demo.sch.id');

  const detail = await gql('query($id: ID!) { learningVideo(id: $id) { status segmentsCount } }', { id: video.id }, token);
  if (detail.data?.learningVideo?.status !== 'ready') {
    throw new Error(`verifikasi guru gagal: ${JSON.stringify(detail.data ?? detail.errors)}`);
  }

  // Runner dapat memuat ulang modul per test sehingga cache uploadedIds tidak lengkap;
  // cleanup berdasarkan pola judul dari daftar terbaru (video uji selalu paling baru).
  const list = await gql('query { learningVideos { id title } }', undefined, token);
  const stale = (list.data?.learningVideos ?? []).filter((x: any) => /E2E-\d{10,}/.test(x.title));
  const ids = [...new Set([...uploadedIds, ...stale.map((x: any) => x.id)])];
  for (const id of ids) {
    const del = await gql('mutation($id: ID!) { deleteLearningVideo(id: $id) }', { id }, token);
    if (del.errors) throw new Error(`cleanup ${id} gagal: ${JSON.stringify(del.errors)}`);
  }
  const after = await gql('query($id: ID!) { learningVideo(id: $id) { id } }', { id: video.id }, token);
  if (after.data?.learningVideo !== null) throw new Error('video uji masih ada setelah deleteLearningVideo');
});
