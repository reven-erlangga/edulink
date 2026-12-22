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
