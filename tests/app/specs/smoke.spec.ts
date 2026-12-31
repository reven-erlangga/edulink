import { test, expect } from '../fixtures/test';

test.describe('app · smoke (POM)', () => {
  test('login page renders the login form', async ({ loginPage }) => {
    await loginPage.open();
    await expect(loginPage.identifier()).toBeVisible();
    await expect(loginPage.password()).toBeVisible();
    await expect(loginPage.submit()).toBeVisible();
  });
});
