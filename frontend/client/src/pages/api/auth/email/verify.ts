import type { APIRoute } from 'astro';
import { verifyEmailCode } from '@/lib/auth-service';
import { AT_COOKIE } from '@/lib/session-cookies';

/** Consume an email-verification OTP (form POST). */
export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const code = String(form.get('code') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value ?? '';
  if (!accessToken) return redirect('/auth/login', 303);
  if (!code) return redirect('/settings/profile/security?error=VALIDATION_FAILED', 303);

  const res = await verifyEmailCode(accessToken, code);
  if (!res.ok) {
    const errCode = res.error?.reason ?? 'EMAIL_CODE_INVALID';
    return redirect(`/settings/profile/security?error=${encodeURIComponent(errCode)}`, 303);
  }
  return redirect('/settings/profile/security?ok=email-verified', 303);
};
