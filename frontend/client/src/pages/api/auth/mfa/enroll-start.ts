import type { APIRoute } from 'astro';
import { startMfaEnrollment } from '@/lib/auth-service';
import {
  AT_COOKIE,
  MFA_PENDING_COOKIE,
  MFA_SECRET_COOKIE,
  sessionCookieOptions,
} from '@/lib/session-cookies';

/**
 * Begin TOTP enrollment (form POST). Works with a full session (profile) or
 * a pending enroll challenge (required-role login). The secret is stashed
 * in a short-lived httpOnly cookie so the security page can display it
 * once, server-rendered, without putting it in a URL.
 */
export const POST: APIRoute = async ({ cookies, redirect }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value ?? '';
  const pendingToken = cookies.get(MFA_PENDING_COOKIE)?.value ?? '';
  const enrollDest = pendingToken && !accessToken ? '/settings/profile/security?enroll=required' : '/settings/profile/security';
  if (!accessToken && !pendingToken) return redirect('/auth/login', 303);

  const res = await startMfaEnrollment(accessToken, pendingToken || undefined);
  if (!res.ok || !res.data?.secret) {
    const code = res.error?.reason ?? 'MFA_FAILED';
    return redirect(`${enrollDest}&error=${encodeURIComponent(code)}`, 303);
  }
  const stash = encodeURIComponent(
    JSON.stringify({ secret: res.data.secret, uri: res.data.otpauth_uri, account: res.data.account_name }),
  );
  cookies.set(MFA_SECRET_COOKIE, stash, sessionCookieOptions(600));
  const sep = enrollDest.includes('?') ? '&' : '?';
  return redirect(`${enrollDest}${sep}started=1`, 303);
};
