import { test, expect } from '../fixtures/blood-test';
import { LoginPage } from '../pages/LoginPage';
import { MfaLoginPage } from '../pages/MfaLoginPage';
import { SecurityPage } from '../pages/SecurityPage';
import { DEMO_ACCOUNTS, DEMO_PASSWORD, URLS } from '../../support/env';
import { totpNow, wrongTotp } from '../../support/totp';

/**
 * MFA journey (Blood Browser via blood fixtures; bundled Chromium fallback):
 * owner login → enroll TOTP from the profile security page → login stops
 * at /auth/mfa → wrong code rejected → right code completes login.
 * Email OTP verification is exercised when Mailpit is reachable (mirrors
 * the forgot-password live-journey gating). MFA is disabled again at the
 * end so other specs sharing the demo owner account stay unaffected.
 */
const mailpit = (process.env.E2E_MAILPIT_URL ?? 'http://127.0.0.1:8026').replace(/\/$/, '');

async function waitForEmailOtp(recipient: string, timeoutMs = 20_000): Promise<string> {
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
          const match = body.match(/Kode verifikasi email Anda:[\s\S]{0,300}?(\d{6})/);
          if (match?.[1]) return match[1];
        }
      }
    } catch {
      /* Mailpit might not be ready yet */
    }
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  throw new Error(`verification email for ${recipient} not captured by Mailpit within ${timeoutMs}ms`);
}

test.describe('app · MFA enrollment and two-step login', () => {
  test('enroll from profile, gate login at /auth/mfa, complete, then disable', async ({
    bloodPage,
    api,
  }) => {
    test.setTimeout(240_000);
    // All POMs must share the Blood Browser page/context (fixtures bound to
    // the default Playwright page would hold a different session).
    const loginPage = new LoginPage(bloodPage);
    const securityPage = new SecurityPage(bloodPage);
    const mfaLoginPage = new MfaLoginPage(bloodPage);
    // Clean slate: if a previous interrupted run left MFA on, disable via API.
    try {
      const session = await api.loginFull(DEMO_ACCOUNTS.owner);
      if (session.access_token) {
        await api.authRequest('/api/v1/auth/mfa/disable', {
          method: 'POST',
          token: session.access_token,
          body: { password: DEMO_PASSWORD },
        });
      }
    } catch {
      /* login may already be pending-MFA; the UI flow below surfaces real errors */
    }

    // 1) Log in (no MFA yet) and enroll from the security page.
    await loginPage.loginAsAdmin();
    await securityPage.open();
    const secret = await securityPage.startEnrollment();
    expect(secret).toMatch(/^[A-Z2-7]{16,}$/);
    await securityPage.confirmEnrollment(totpNow(secret));
    await expect(securityPage.mfaStatus()).toContainText(/MFA aktif|MFA active/i);

    // 2) Email verification OTP (best-effort: only when Mailpit is up).
    let mailpitUp = false;
    try {
      const probe = await fetch(`${mailpit}/api/v1/messages`, { signal: AbortSignal.timeout(2000) });
      mailpitUp = probe.ok;
    } catch {
      mailpitUp = false;
    }
    if (mailpitUp) {
      await securityPage.requestEmailCode();
      const otp = await waitForEmailOtp(DEMO_ACCOUNTS.owner);
      await securityPage.open();
      await securityPage.verifyEmail(otp);
    }

    // 3) Log out, log in again: password alone must stop at /auth/mfa.
    await bloodPage.context().request.post(`${URLS.client}/api/auth/logout`, {
      maxRedirects: 0,
      headers: { origin: URLS.client },
    });
    await loginPage.open();
    await loginPage.identifier().fill(DEMO_ACCOUNTS.owner);
    await loginPage.password().fill(DEMO_PASSWORD);
    await loginPage.submit().click();
    await mfaLoginPage.expectOpen();

    await mfaLoginPage.submitCode(wrongTotp(secret));
    await mfaLoginPage.expectRejected();

    await mfaLoginPage.submitCode(totpNow(secret));
    await mfaLoginPage.expectCompleted();

    // 4) Cleanup: disable MFA so shared demo accounts stay usable.
    await securityPage.open();
    await securityPage.disableMfa(DEMO_PASSWORD);
  });
});
