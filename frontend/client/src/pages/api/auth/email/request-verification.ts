import type { APIRoute } from 'astro';
import { requestEmailVerification } from '@/lib/auth-service';
import { AT_COOKIE } from '@/lib/session-cookies';

/** Send a fresh email-verification OTP to the account email (form POST). */
export const POST: APIRoute = async ({ cookies, redirect }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value ?? '';
  if (!accessToken) return redirect('/auth/login', 303);

  const res = await requestEmailVerification(accessToken);
  if (!res.ok) {
    const code = res.error?.reason ?? 'EMAIL_SEND_FAILED';
    return redirect(`/settings/profile/security?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/settings/profile/security?ok=email-code-sent', 303);
};
