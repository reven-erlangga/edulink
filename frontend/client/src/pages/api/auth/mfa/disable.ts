import type { APIRoute } from 'astro';
import { disableMfa } from '@/lib/auth-service';
import { AT_COOKIE } from '@/lib/session-cookies';

/** Disable MFA after password re-authentication (form POST). */
export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const password = String(form.get('password') || '');
  const accessToken = cookies.get(AT_COOKIE)?.value ?? '';
  if (!accessToken) return redirect('/auth/login', 303);
  if (!password) return redirect('/settings/profile/security?error=VALIDATION_FAILED', 303);

  const res = await disableMfa(accessToken, password);
  if (!res.ok) {
    const code = res.error?.reason ?? 'MFA_FAILED';
    return redirect(`/settings/profile/security?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/settings/profile/security?ok=mfa-disabled', 303);
};
