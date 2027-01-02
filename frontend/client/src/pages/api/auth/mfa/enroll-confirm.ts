import type { APIRoute } from 'astro';
import { confirmMfaEnrollment } from '@/lib/auth-service';
import {
  AT_COOKIE,
  MFA_PENDING_COOKIE,
  MFA_SECRET_COOKIE,
  SD_COOKIE,
  applyLoginCookies,
  applyNoStore,
} from '@/lib/session-cookies';
import { loginSuccessTarget } from '@/lib/login-flow';

/** Confirm TOTP enrollment with a code (form POST). Pending-enroll logins complete here with full tokens. */
export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const code = String(form.get('code') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value ?? '';
  const pendingToken = cookies.get(MFA_PENDING_COOKIE)?.value ?? '';
  const enrollDest = pendingToken && !accessToken ? '/settings/profile/security?enroll=required' : '/settings/profile/security';
  if (!accessToken && !pendingToken) return redirect('/auth/login', 303);
  if (!code) return redirect(`${enrollDest}&error=VALIDATION_FAILED`, 303);

  const res = await confirmMfaEnrollment({ token: accessToken || undefined, pendingToken: pendingToken || undefined, code });
  if (!res.ok || !res.data) {
    const codeErr = res.error?.reason ?? 'MFA_INVALID_CODE';
    return redirect(`${enrollDest}&error=${encodeURIComponent(codeErr)}`, 303);
  }
  cookies.delete(MFA_SECRET_COOKIE, { path: '/' });
  if (res.data.access_token) {
    // Required-role pending login completed by enrollment.
    applyLoginCookies(cookies, res.data, cookies.get(SD_COOKIE)?.value ?? '');
    cookies.delete(MFA_PENDING_COOKIE, { path: '/' });
    return applyNoStore(redirect(loginSuccessTarget(res.data, request), 303));
  }
  return redirect('/settings/profile/security?ok=mfa-enabled', 303);
};
