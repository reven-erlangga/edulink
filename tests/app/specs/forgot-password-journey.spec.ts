import { test, expect } from '../fixtures/blood-test';
import { URLS } from '../../support/env';

/**
 * Forgot-password journeys (POM, see .agents/rules/e2e-pom.md).
 * Covers the two-state page (request link → set new password) for the admin
 * surface and the teacher / education public routes used by teacher, student,
 * and parent accounts. The live email journey is env-gated.
 */
test.describe('app · forgot password journey (POM)', () => {
  test('admin: request state asks for identifier only', async ({ forgotPasswordPage }) => {
    await forgotPasswordPage.open();
    await forgotPasswordPage.expectRequestState();
    await expect(forgotPasswordPage.submit()).toBeVisible();
  });

  test('admin: generic sent state never reveals account existence', async ({ forgotPasswordPage }) => {
    await forgotPasswordPage.openSent('demo');
    await forgotPasswordPage.expectGenericSent();
    await expect(forgotPasswordPage.status()).not.toContainText(/tidak terdaftar|not found/i);
  });

  test('admin: email link opens the set-new-password state with token preserved', async ({
    forgotPasswordPage,
  }) => {
    await forgotPasswordPage.openWithToken('T1-token-demo');
    await forgotPasswordPage.expectResetState();
    await expect(forgotPasswordPage.page.locator('input[name="token"]')).toHaveValue('T1-token-demo');
  });

  test('admin: password mismatch is rejected and keeps the reset state', async ({ forgotPasswordPage }) => {
    await forgotPasswordPage.openWithToken('T1-token-demo');
    await forgotPasswordPage.submitReset('StrongPass123', 'DifferentPass123');
    await forgotPasswordPage.expectResetState();
    await expect(forgotPasswordPage.alert()).toBeVisible();
    await expect(forgotPasswordPage.page).toHaveURL(/error=PASSWORD_MISMATCH/);
  });

  test('admin: completed reset shows the sign-in link', async ({ forgotPasswordPage }) => {
    await forgotPasswordPage.openDone();
    await expect(forgotPasswordPage.status()).toBeVisible();
    await expect(forgotPasswordPage.page.locator('a[href^="/auth/login"]')).toBeVisible();
  });

  for (const surface of ['teacher', 'education'] as const) {
    test(`${surface}: public /forgot-password route renders the request state`, async ({
      teacherForgotPasswordPage,
      educationForgotPasswordPage,
    }) => {
      const page = surface === 'teacher' ? teacherForgotPasswordPage : educationForgotPasswordPage;
      await page.open();
      await page.expectRequestState();
    });

    test(`${surface}: token link renders the reset state with policy hints from config`, async ({
      bloodPage,
      teacherForgotPasswordPage,
      educationForgotPasswordPage,
    }) => {
      // Policy endpoint is proxied by the client BFF; stub it in the browser.
      await bloodPage.route('**/api/auth/password-policy', (route) =>
        route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({
            min_length: 12,
            max_length: 64,
            require_uppercase: true,
            require_lowercase: true,
            require_digit: true,
            require_symbol: true,
          }),
        }),
      );
      const page = surface === 'teacher' ? teacherForgotPasswordPage : educationForgotPasswordPage;
      await page.openWithToken('T1-token-demo');
      await page.expectResetState();
      await expect(page.password()).toHaveAttribute('minlength', '12');
      await expect(
        page.policyHints().filter({ hasText: /Minimal 12 karakter|At least 12 characters/ }),
      ).toBeVisible();
    });

    test(`${surface}: password mismatch shows inline error without calling the API`, async ({
      bloodPage,
      teacherForgotPasswordPage,
      educationForgotPasswordPage,
    }) => {
      let resetCalled = false;
      await bloodPage.route('**/api/auth/reset-password', async (route) => {
        resetCalled = true;
        await route.abort();
      });
      const page = surface === 'teacher' ? teacherForgotPasswordPage : educationForgotPasswordPage;
      await page.openWithToken('T1-token-demo');
      await page.submitReset('StrongPass123', 'DifferentPass123');
      await expect(page.alert()).toBeVisible();
      await expect(page.alert()).toContainText(/tidak sama|does not match/i);
      await expect(page.password()).toBeVisible();
      expect(resetCalled).toBe(false);
    });
  }
});

/** Env-gated live journey: real auth service + Plunk/Mailpit + client dev server. */
test.describe('app · forgot password live journey', () => {
  const email = process.env.E2E_FORGOT_EMAIL ?? '';
  const newPassword = process.env.E2E_FORGOT_PASSWORD ?? 'E2E-Reset-Password-2027';
  const tenant = process.env.E2E_FORGOT_TENANT ?? 'demo';
  const mailpit = (process.env.E2E_MAILPIT_URL ?? 'http://127.0.0.1:8026').replace(/\/$/, '');

  async function waitForResetToken(recipient: string, timeoutMs = 20_000): Promise<string> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      try {
        const listRes = await fetch(`${mailpit}/api/v1/messages`);
        if (listRes.ok) {
          const list = (await listRes.json()) as {
            messages?: Array<{ ID: string; To?: Array<{ Address: string }> }>;
          };
          for (const msg of list.messages ?? []) {
            if (!(msg.To ?? []).some((to) => to.Address.toLowerCase() === recipient.toLowerCase())) continue;
            const detailRes = await fetch(`${mailpit}/api/v1/message/${encodeURIComponent(msg.ID)}`);
            if (!detailRes.ok) continue;
            const detail = (await detailRes.json()) as { HTML?: string; Text?: string };
            const body = `${detail.HTML ?? ''}\n${detail.Text ?? ''}`;
            const match = body.match(/\/auth\/forgot-password\?[^"\s]*token=([A-Za-z0-9_-]+)/);
            if (match?.[1]) return match[1];
          }
        }
      } catch {
        /* Mailpit might not be ready yet */
      }
      await new Promise((resolve) => setTimeout(resolve, 500));
    }
    throw new Error(`reset email for ${recipient} not captured by Mailpit within ${timeoutMs}ms`);
  }

  test('request link → email token → set new password → login page', async ({
    forgotPasswordPage,
  }) => {
    test.skip(!email, 'set E2E_FORGOT_EMAIL (with auth service, Plunk/Mailpit and client running)');
    await forgotPasswordPage.open(tenant);
    await forgotPasswordPage.requestLink(email);
    await forgotPasswordPage.expectGenericSent();

    const token = await waitForResetToken(email);
    await forgotPasswordPage.openWithToken(token, tenant);
    await forgotPasswordPage.expectResetState();
    await forgotPasswordPage.submitReset(newPassword, newPassword);
    await expect(forgotPasswordPage.page).toHaveURL(/ok=1/);
    await expect(forgotPasswordPage.status()).toBeVisible();

    // Both surfaces get the same reset result; the client login page exposes the link.
    await forgotPasswordPage.goto(`${URLS.client}/auth/login`);
    await expect(forgotPasswordPage.page.locator('a[href^="/auth/forgot-password"]')).toBeVisible();
  });
});
