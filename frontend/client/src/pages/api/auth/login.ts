import type { APIRoute } from 'astro';
import { loginCredentials } from '@/lib/auth-service';
import { issueHandoff } from '@/lib/handoff';
import { surfaceAppUrl } from '@/lib/hydra';
import { tenantSlugForHost } from '@/lib/tenant';
import {
  ACCESS_MAX_AGE,
  AT_COOKIE,
  RT_COOKIE,
  SD_COOKIE,
  AUTH_SRC_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  IDT_COOKIE,
  REFRESH_MAX_AGE,
  applyNoStore,
  sessionCookieOptions,
} from '@/lib/session-cookies';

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
  if (!res.ok || !payload?.access_token) {
    const code = res.error?.reason ?? 'LOGIN_FAILED';
    return redirect(`/auth/login?error=${encodeURIComponent(code)}`, 303);
  }

  cookies.set(AT_COOKIE, payload.access_token, sessionCookieOptions(ACCESS_MAX_AGE));
  cookies.set(RT_COOKIE, payload.refresh_token, sessionCookieOptions(REFRESH_MAX_AGE));
  cookies.set(SD_COOKIE, subdomain, sessionCookieOptions(REFRESH_MAX_AGE));
  if (payload.id_token) {
    cookies.set(IDT_COOKIE, payload.id_token, sessionCookieOptions(REFRESH_MAX_AGE));
  }
  cookies.set(AUTH_SRC_COOKIE, 'hydra', sessionCookieOptions(REFRESH_MAX_AGE));
  cookies.set(
    HYDRA_EXP_COOKIE,
    String(Math.floor(Date.now() / 1000) + (payload.expires_in ?? 900)),
    sessionCookieOptions(REFRESH_MAX_AGE),
  );

  const roles = payload.roles ?? (payload.role ? [payload.role] : []);
  // Cookie surface harus menamai client Hydra penerbit token — refresh BFF
  // berikutnya memakai client yang sama (token Hydra terikat client).
  const loginSurface = roles.includes('teacher')
    ? 'teacher'
    : roles.includes('student') || roles.includes('parent')
      ? 'education'
      : 'client';
  cookies.set(AUTH_SURFACE_COOKIE, loginSurface, sessionCookieOptions(REFRESH_MAX_AGE));
  // Surface SPA: access token hanya lewat code handoff sekali pakai di
  // fragment (refresh tetap di cookie httpOnly BFF) — lihat
  // docs/auth-bff-spa-unification.md. Surface client tetap redirect biasa.
  if (roles.includes('teacher')) {
    const code = issueHandoff('teacher', payload.access_token, payload.expires_in ?? 900);
    return applyNoStore(redirect(`${surfaceAppUrl('teacher', new URL(request.url))}/auth/callback#handoff=${code}`, 303));
  }
  if (roles.includes('student') || roles.includes('parent')) {
    const code = issueHandoff('education', payload.access_token, payload.expires_in ?? 900);
    return applyNoStore(redirect(`${surfaceAppUrl('education', new URL(request.url))}/auth/callback#handoff=${code}`, 303));
  }
  return applyNoStore(redirect('/settings/profile', 303));
};
