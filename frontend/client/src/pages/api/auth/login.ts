import type { APIRoute } from 'astro';
import { gql, AT_COOKIE, RT_COOKIE, SD_COOKIE } from '@/lib/gql/server';
import {
  AUTH_SRC_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  applyNoStore,
} from '@/lib/session-cookies';

const TEACHER_APP_ENV =
  process.env.PUBLIC_TEACHER_APP_URL ??
  (import.meta.env as Record<string, string | undefined>).PUBLIC_TEACHER_APP_URL;
const EDUCATION_APP_ENV =
  process.env.PUBLIC_EDUCATION_APP_URL ??
  (import.meta.env as Record<string, string | undefined>).PUBLIC_EDUCATION_APP_URL;

/**
 * URL app surface: env eksplisit dipakai apa adanya (produksi);
 * tanpa env, dev membangun dari host tenant saat ini dengan port app
 * (yadika.localhost:4321 → guru diarahkan ke yadika.localhost:4323).
 */
function surfaceAppUrl(kind: 'teacher' | 'education', request: Request): string {
  const configured = kind === 'teacher' ? TEACHER_APP_ENV : EDUCATION_APP_ENV;
  if (configured) return configured;
  const url = new URL(request.url);
  const port = kind === 'teacher' ? '4323' : '4324';
  return `${url.protocol}//${url.hostname}:${port}/`;
}
import { tenantSlugForHost } from '@/lib/tenant';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();

  // Tenant identity selalu dari Host/subdomain yang server-validated —
  // tidak pernah dari input form.
  const host = request.headers.get('host') ?? new URL(request.url).host;
  const subdomain = tenantSlugForHost(host) ?? '';

  // US-01/US-04: identifier bisa email / NIS / nomor HP (backend normalisasi)
  const identifier = String(form.get('identifier') || form.get('email') || '').trim();
  const password = String(form.get('password') || '');

  if (!subdomain) {
    return redirect('/auth/login?error=TENANT_NOT_FOUND', 303);
  }
  if (!identifier || !password) {
    return redirect('/auth/login?error=EMPTY_FIELDS', 303);
  }

  const res = await gql(
    `mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken refreshToken } }`,
    { a: { subdomain, email: identifier, password } },
  );

  const payload = res?.data?.authLogin;
  if (!payload?.accessToken) {
    const msg = res?.errors?.[0]?.extensions?.code ?? 'LOGIN_FAILED';
    return redirect(`/auth/login?error=${encodeURIComponent(msg)}`, 303);
  }

  cookies.set(AT_COOKIE, payload.accessToken, {
    httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 14,
  });
  cookies.set(RT_COOKIE, payload.refreshToken, {
    httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28,
  });
  cookies.set(SD_COOKIE, subdomain, {
    httpOnly: true, sameSite: 'lax', path: '/', maxAge: 60 * 60 * 24 * 28,
  });
  // Login legacy menonaktifkan sesi Hydra sebelumnya di browser ini.
  cookies.delete(AUTH_SRC_COOKIE, { path: '/' });
  cookies.delete(AUTH_SURFACE_COOKIE, { path: '/' });
  cookies.delete(HYDRA_EXP_COOKIE, { path: '/' });

  // Redirect per peran (plans/30): guru → surface teacher, siswa/orang tua → education.
  const meRes = await gql<{ me: { roles: Array<{ role: string }> } | null }>(
    `query { me { roles { role } } }`,
    undefined,
    payload.accessToken,
  );
  const roles = meRes.data?.me?.roles.map((r) => r.role) ?? [];
  if (roles.includes('teacher')) return applyNoStore(redirect(surfaceAppUrl('teacher', request), 303));
  if (roles.includes('student') || roles.includes('parent')) return applyNoStore(redirect(surfaceAppUrl('education', request), 303));
  return applyNoStore(redirect('/settings/profile', 303));
};
