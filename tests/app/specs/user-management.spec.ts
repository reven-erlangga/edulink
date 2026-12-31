import { test, expect } from '../fixtures/test';
import { URLS } from '../../support/env';

test.describe('app · admin users (POM)', () => {
  test('admin login redirects to profile and users page lists a table', async ({
    page,
    loginPage,
    usersPage,
  }) => {
    await loginPage.loginAsAdmin();
    expect(page.url()).toContain('/settings/profile');

    await usersPage.open();
    await usersPage.waitForTable();
    await expect(usersPage.table()).toBeVisible();
    void URLS;
  });
});
