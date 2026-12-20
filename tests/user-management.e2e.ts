import { test } from '@e2e-dev/web';
import { expect } from 'e2e';

test('admin login redirects to profil', async ({ app, browser, screen }) => {
  await app.open('/auth/masuk');
  await screen.getByLabel('Email').fill('owner@demo.sch.id');
  await screen.getByLabel('Password').fill('demo-password');
  // form field name maybe email/password; fallback by test id not available
  await browser.locator('button[type="submit"]').click();
  await browser.waitForURL(/\/profil/, { timeout: 15000 });
  await expect(browser).toHaveURL(/\/profil/);
});

test('users page lists users', async ({ app, browser, screen }) => {
  // login first
  await app.open('/auth/masuk');
  await screen.getByLabel('Email').fill('owner@demo.sch.id');
  await screen.getByLabel('Password').fill('demo-password');
  await browser.locator('button[type="submit"]').click();
  await browser.waitForURL(/\/profil/, { timeout: 15000 });

  await app.open('/users');
  await expect(browser.locator('table')).toBeVisible();
});
