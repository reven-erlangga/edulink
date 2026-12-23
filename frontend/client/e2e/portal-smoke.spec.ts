import { expect, test } from '@playwright/test';

/** Smoke E2E portal SaaS: login operator → daftar sekolah → ringkasan sekolah. */
test('operator login dan membuka ringkasan sekolah', async ({ page }) => {
  await page.goto('/admin/login');
  await page.locator('input[type="email"]').fill('operator@edulink.id');
  await page.locator('input[type="password"]').fill('password');
  await page.getByRole('button', { name: /Sign in/i }).click();
  await page.waitForURL('/admin', { timeout: 20_000 });

  await page.goto('/admin/tenants');
  await page.locator('table tbody tr').first().waitFor({ timeout: 20_000 });
  await expect(page.locator('table tbody tr').first()).toContainText(/Siap dipakai|Menunggu admin sekolah|Dihentikan sementara/, { timeout: 20_000 });

  await page.locator('table tbody tr').first().locator('a').first().click();
  await page.waitForURL(/\/admin\/tenants\//, { timeout: 20_000 });
  await expect(page.getByText('Ringkasan Sekolah')).toBeVisible();
  await expect(page.getByText('Jumlah Guru')).toBeVisible();
});

/** MVP operator: buat sekolah (form wizard) + menu Kelola DPA terlihat. */
test('operator membuka form daftar sekolah dan kelola DPA', async ({ page }) => {
  await page.goto('/admin/login');
  await page.locator('input[type="email"]').fill('operator@edulink.id');
  await page.locator('input[type="password"]').fill('password');
  await page.getByRole('button', { name: /Sign in/i }).click();
  await page.waitForURL('/admin', { timeout: 20_000 });

  await page.goto('/admin/tenants');
  await expect(page.getByText('Yayasan & Klien').first()).toBeVisible();

  await page.goto('/admin/dpa-versions');
  await expect(page.getByRole('heading').first()).toContainText(/Versi DPA/);
});

/** SaaS admin mengirim pengumuman ke yayasan lewat aksi tabel tenant. */
test('operator mengirim pengumuman ke yayasan', async ({ page, request }) => {
  await page.goto('/admin/login');
  await page.locator('input[type="email"]').fill('operator@edulink.id');
  await page.locator('input[type="password"]').fill('password');
  await page.getByRole('button', { name: /Sign in/i }).click();
  await page.waitForURL('/admin', { timeout: 20_000 });

  await page.goto('/admin/tenants');
  await page.locator('table tbody tr').first().waitFor({ timeout: 20_000 });
  await page.getByRole('searchbox', { name: 'Search', exact: true }).fill('demo');
  await expect(page.locator('table tbody tr', { hasText: 'Yayasan Demo' }).first()).toBeVisible({ timeout: 20_000 });

  // Aksi baris tenant aktif dirender sebagai tombol inline di Filament.
  const activeRow = page.locator('table tbody tr', { hasText: 'Yayasan Demo' }).first();
  await activeRow.getByRole('button', { name: /Kirim Pengumuman/ }).click();

  const title = `E2E SaaS ${Date.now()}`;
  await page.getByRole('textbox', { name: /Judul pengumuman/ }).fill(title);
  await page.getByRole('textbox', { name: /Isi pengumuman/ }).fill('Pengumuman e2e dari SaaS admin.');
  await page.getByRole('dialog').getByRole('button', { name: 'Submit' }).click();
  await expect(page.getByRole('dialog')).toBeHidden({ timeout: 20_000 });

  // Hasil akhir: owner yayasan demo melihat pengumuman foundation ini.
  const backend = 'http://127.0.0.1:8100/graphql';
  const loginRes = await request.post(backend, {
    data: {
      query: 'mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }',
      variables: { a: { subdomain: 'demo', email: 'owner@demo.sch.id', password: 'demo-password' } },
    },
  });
  const token = (await loginRes.json())?.data?.authLogin?.accessToken;
  expect(token).toBeTruthy();
  await expect
    .poll(async () => {
      const listRes = await request.post(backend, {
        data: { query: 'query { announcements { title audience } }' },
        headers: { Authorization: `Bearer ${token}` },
      });
      const list = await listRes.json();
      return list?.data?.announcements ?? [];
    }, { timeout: 20_000 })
    .toContainEqual(expect.objectContaining({ title, audience: 'foundation' }));
});
