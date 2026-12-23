import { expect, test, type Page } from '@playwright/test';

/**
 * E2E MVP (6 area penilaian) — direkam video bila E2E_VIDEO=1:
 *   E2E_VIDEO=1 pnpm exec playwright test --project=client e2e/mvp-flows.spec.ts
 * Video (.webm) tersimpan di test-results/ untuk ditonton & dinilai.
 */
test.use({ viewport: { width: 360, height: 640 } });

async function loginOwner(page: Page): Promise<void> {
  await page.goto('/auth/login');
  await page.getByLabel(/Email/i).fill('owner@demo.sch.id');
  await page.getByLabel(/Kata sandi|Password/i).fill('demo-password');
  await page.getByRole('button', { name: /Masuk|Login|Sign in/i }).click();
  await page.waitForURL(/settings\/profile|\/$/, { timeout: 20_000 });
}

async function assertNoHorizontalOverflow(page: Page): Promise<void> {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

async function visit(page: Page, path: string, heading: RegExp): Promise<void> {
  await page.goto(path);
  await expect(page.getByRole('heading').first()).toBeVisible();
  await expect(page.getByRole('heading').first()).toContainText(heading);
  await assertNoHorizontalOverflow(page);
  await page.waitForTimeout(700);
}

test('MVP 1: manajemen pengguna (daftar, undangan, impor siswa)', async ({ page }) => {
  await loginOwner(page);
  await visit(page, '/users', /Manajemen Pengguna/);
  await visit(page, '/users/invitations', /Undangan/);
  await page.goto('/students/import');
  await expect(page.locator('input[type="file"]')).toBeVisible();
  await assertNoHorizontalOverflow(page);
});

test('MVP 2: data akademik (kelas, mata pelajaran, jadwal)', async ({ page }) => {
  await loginOwner(page);
  await visit(page, '/classes', /Kelas/);
  await visit(page, '/subjects', /Mata Pelajaran/);
  await visit(page, '/schedule', /Jadwal/);
});

test('MVP 3: presensi, materi, tugas, nilai (halaman guru)', async ({ page }) => {
  await loginOwner(page);
  await visit(page, '/attendance', /Absensi|Presensi/);
  await visit(page, '/materials', /Materi/);
  await visit(page, '/assignments', /Tugas/);
  await visit(page, '/grades', /Nilai/);
});

test('MVP 4: pengumuman dan notifikasi in-app', async ({ page }) => {
  await loginOwner(page);
  await visit(page, '/announcements', /Pengumuman/);
  await visit(page, '/notifications', /Notifikasi/);
});

test('MVP 6: yayasan membuat pengumuman dari UI (audiens admin sekolah)', async ({ page }) => {
  await loginOwner(page);
  await page.goto('/announcements');
  await expect(page.getByRole('heading').first()).toContainText(/Pengumuman/);

  const title = `E2E Pengumuman ${Date.now()}`;
  await page.getByLabel(/Judul/).first().fill(title);
  await page.getByLabel(/Isi pengumuman/).fill('Isi pengumuman e2e dari yayasan.');
  await page.waitForTimeout(500);
  await page.getByRole('button', { name: 'Terbitkan' }).click();
  await page.waitForURL(/created=1/, { timeout: 20_000 });
  await expect(page.getByRole('heading', { name: title }).first()).toBeVisible();
  await page.waitForTimeout(700);
});

test('MVP 5: wali murid melihat presensi, nilai, dan tugas anaknya', async ({ page, request }) => {
  // Wali nyata diarahkan middleware client ke app education (:4324, surface
  // PWA siswa/wali terpisah — di luar webServer e2e ini). Maka di sini:
  // (a) jalur data wali diverifikasi sungguhan via API (login wali →
  //     myChildren → studentAssignments anak sendiri),
  // (b) UI halaman anak dibuka dengan sesi owner sebagai preview
  //     (backend tetap men-scope per role).
  const backend = 'http://127.0.0.1:8100/graphql';
  const login = await request.post(backend, {
    data: {
      query: 'mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }',
      variables: { a: { subdomain: 'demo', email: 'ortu@demo.sch.id', password: 'demo-password' } },
    },
  });
  const loginJson = await login.json();
  const token = loginJson?.data?.authLogin?.accessToken as string | undefined;
  expect(token, 'login wali demo harus berhasil').toBeTruthy();

  const wali = async (query: string, variables?: Record<string, unknown>) => {
    const r = await request.post(backend, {
      data: { query, variables },
      headers: { Authorization: `Bearer ${token}` },
    });
    return r.json();
  };
  const kids = await wali('query { myChildren { id fullName } }');
  const childId = kids?.data?.myChildren?.[0]?.id as string | undefined;
  expect(childId, 'wali demo harus punya anak tertaut').toBeTruthy();

  const tasks = await wali(
    'query($s: ID!) { studentAssignments(studentId: $s) { id title submitted } }',
    { s: childId },
  );
  expect(tasks.errors, 'wali membaca tugas anaknya sendiri').toBeUndefined();
  expect(Array.isArray(tasks.data.studentAssignments)).toBe(true);
  await page.waitForTimeout(700);

  await loginOwner(page);
  await page.goto(`/parent/children/${childId}`);
  await expect(page.getByText(/Bulan ini/)).toBeVisible();
  await expect(page.getByText(/Rapor yang diterbitkan/)).toBeVisible();
  await expect(page.getByText(/Tugas Anak/)).toBeVisible();
  await assertNoHorizontalOverflow(page);
  await page.waitForTimeout(900);
});
