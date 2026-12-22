import { expect, test } from '@playwright/test';

/** Smoke E2E MVP: login owner demo → dashboard → daftar siswa → halaman import. */
test('login owner demo dan navigasi ke siswa/import', async ({ page }) => {
  await page.goto('/auth/login');
  await page.getByLabel(/Email/i).fill('owner@demo.sch.id');
  await page.getByLabel(/Kata sandi|Password/i).fill('demo-password');
  await page.getByRole('button', { name: /Masuk|Login|Sign in/i }).click();
  await page.waitForURL(/settings\/profile|\/$/, { timeout: 20_000 });

  await page.goto('/students');
  await expect(page.getByRole('heading').first()).toBeVisible();

  await page.goto('/students/import');
  await expect(page.getByRole('heading').first()).toBeVisible();
  await expect(page.locator('input[type="file"]')).toBeVisible();
});
