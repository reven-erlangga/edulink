import type { APIRoute } from 'astro';
import { loginCredentials } from '@/lib/auth-service';
import { tenantSlugForHost } from '@/lib/tenant';
import {
  MFA_PENDING_COOKIE,
  REFRESH_MAX_AGE,
  SD_COOKIE,
  applyLoginCookies,
  applyNoStore,
  sessionCookieOptions,
} from '@/lib/session-cookies';
import { loginSuccessTarget } from '@/lib/login-flow';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const host = request.headers.get('host') ?? new URL(request.url).host;
  const subdomain = tenantSlugForHost(host) ?? '';
  const identifier = String(form.get('identifier') || form.get('email') || '').trim();
  const password = String(form.get('password') || '');

  if (!subdomain) return redirect('/auth/login?error=TENANT_NOT_FOUND', 303);
  if (!identifier || !password) return redirect('/auth/login?error=EMPTY_FIELDS', 303);

  const res = await loginCredentials({ tenant: subdomain, identifier, password, device: 'web-admin', host });
  const payload = res.data;

  // MFA second step: password accepted but no session yet. Stash the
  // pending token in an httpOnly cookie and continue at the MFA step
  // (or mandatory enrollment for required roles).
  if (res.ok && payload?.mfa_required && payload.mfa_token) {
    cookies.set(
      MFA_PENDING_COOKIE,
      payload.mfa_token,
      sessionCookieOptions(payload.mfa_expires_in && payload.mfa_expires_in > 0 ? payload.mfa_expires_in : 600),
    );
    cookies.set(SD_COOKIE, subdomain, sessionCookieOptions(REFRESH_MAX_AGE));
    const dest = payload.enrollment_required
      ? '/settings/profile/security?enroll=required'
      : '/auth/mfa';
    return applyNoStore(redirect(dest, 303));
  }

  if (!res.ok || !payload?.access_token) {
    const code = res.error?.reason ?? 'LOGIN_FAILED';
    return redirect(`/auth/login?error=${encodeURIComponent(code)}`, 303);
  }

  applyLoginCookies(cookies, payload, subdomain);
  return applyNoStore(redirect(loginSuccessTarget(payload, request), 303));
};
