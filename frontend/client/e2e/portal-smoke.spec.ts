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
test('operator mengirim pengumuman ke yayasan', async ({ page }) => {
  await page.goto('/admin/login');
  await page.locator('input[type="email"]').fill('operator@edulink.id');
  await page.locator('input[type="password"]').fill('password');
  await page.getByRole('button', { name: /Sign in/i }).click();
  await page.waitForURL('/admin', { timeout: 20_000 });

  await page.goto('/admin/tenants');
  await page.locator('table tbody tr').first().waitFor({ timeout: 20_000 });

  // Aksi baris tenant aktif dirender sebagai tombol inline di Filament.
  const activeRow = page.locator('table tbody tr', { hasText: 'Siap dipakai' }).first();
  await activeRow.getByRole('button', { name: /Kirim Pengumuman/ }).click();

  await page.getByRole('textbox', { name: /Judul pengumuman/ }).fill(`E2E SaaS ${Date.now()}`);
  await page.getByRole('textbox', { name: /Isi pengumuman/ }).fill('Pengumuman e2e dari SaaS admin.');
  await page.getByRole('button', { name: /Kirim Pengumuman|Submit/i }).last().click();

  await expect(page.getByText(/Pengumuman terkirim ke admin yayasan/)).toBeVisible({ timeout: 20_000 });
});
