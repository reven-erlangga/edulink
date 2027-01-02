import type { APIRoute } from 'astro';
import { verifyMfaLogin } from '@/lib/auth-service';
import {
  MFA_PENDING_COOKIE,
  SD_COOKIE,
  applyLoginCookies,
  applyNoStore,
} from '@/lib/session-cookies';
import { loginSuccessTarget } from '@/lib/login-flow';

/** Second-step MFA completion (form POST, zero-JS): pending cookie + TOTP code -> full session. */
export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const code = String(form.get('code') || '').trim();
  const pendingToken = cookies.get(MFA_PENDING_COOKIE)?.value ?? '';
  if (!pendingToken) return redirect('/auth/login?error=MFA_CHALLENGE_INVALID', 303);
  if (!code) return redirect('/auth/mfa?error=VALIDATION_FAILED', 303);

  const res = await verifyMfaLogin(pendingToken, code);
  const payload = res.data;
  if (!res.ok || !payload?.access_token) {
    const codeErr = res.error?.reason ?? 'MFA_INVALID_CODE';
    return redirect(`/auth/mfa?error=${encodeURIComponent(codeErr)}`, 303);
  }

  applyLoginCookies(cookies, payload, cookies.get(SD_COOKIE)?.value ?? '');
  cookies.delete(MFA_PENDING_COOKIE, { path: '/' });
  return applyNoStore(redirect(loginSuccessTarget(payload, request), 303));
};
