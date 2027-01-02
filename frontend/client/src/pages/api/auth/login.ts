import type { APIRoute } from 'astro';
import { loginCredentials } from '@/lib/auth-service';
import { tenantSlugForHost } from '@/lib/tenant';
import {
  AT_COOKIE,
  RT_COOKIE,
  SD_COOKIE,
  AUTH_SRC_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  IDT_COOKIE,
  applyNoStore,
} from '@/lib/session-cookies';

const TEACHER_APP_ENV =
  process.env.PUBLIC_TEACHER_APP_URL ??
  (import.meta.env as Record<string, string | undefined>).PUBLIC_TEACHER_APP_URL;
const EDUCATION_APP_ENV =
  process.env.PUBLIC_EDUCATION_APP_URL ??
  (import.meta.env as Record<string, string | undefined>).PUBLIC_EDUCATION_APP_URL;

function surfaceAppUrl(kind: 'teacher' | 'education', request: Request): string {
  const configured = kind === 'teacher' ? TEACHER_APP_ENV : EDUCATION_APP_ENV;
  if (configured) return configured;
  const url = new URL(request.url);
  const port = kind === 'teacher' ? '4323' : '4324';
  return `${url.protocol}//${url.hostname}:${port}/`;
}

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const host = request.headers.get('host') ?? new URL(request.url).host;
  const subdomain = tenantSlugForHost(host) ?? '';
  const identifier = String(form.get('identifier') || form.get('email') || '').trim();
  const password = String(form.get('password') || '');

  if (!subdomain) return redirect('/auth/login?error=TENANT_NOT_FOUND', 303);
  if (!identifier || !password) return redirect('/auth/login?error=EMPTY_FIELDS', 303);

  const res = await loginCredentials({ tenant: subdomain, identifier, password, device: 'web-admin' });
  const payload = res.data;
  if (!res.ok || !payload?.access_token) {
    const code = res.error?.reason ?? 'LOGIN_FAILED';
    return redirect(`/auth/login?error=${encodeURIComponent(code)}`, 303);
  }

  cookies.set(AT_COOKIE, payload.access_token, {
    httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 14,
  });
  cookies.set(RT_COOKIE, payload.refresh_token, {
    httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28,
  });
  cookies.set(SD_COOKIE, subdomain, {
    httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28,
  });
  if (payload.id_token) {
    cookies.set(IDT_COOKIE, payload.id_token, {
      httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28,
    });
  }
  cookies.set(AUTH_SRC_COOKIE, 'hydra', { httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28 });
  cookies.set(AUTH_SURFACE_COOKIE, 'client', { httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28 });
  cookies.set(HYDRA_EXP_COOKIE, String(Math.floor(Date.now() / 1000) + (payload.expires_in ?? 900)), {
    httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28,
  });

  const roles = payload.roles ?? (payload.role ? [payload.role] : []);
  if (roles.includes('teacher')) return applyNoStore(redirect(surfaceAppUrl('teacher', request), 303));
  if (roles.includes('student') || roles.includes('parent')) {
    return applyNoStore(redirect(surfaceAppUrl('education', request), 303));
  }
  return applyNoStore(redirect('/settings/profile', 303));
};
