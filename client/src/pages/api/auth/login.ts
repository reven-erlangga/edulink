import type { APIRoute } from 'astro';
import { gql, AT_COOKIE, RT_COOKIE, SD_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const subdomain = String(form.get('subdomain') || '').trim().toLowerCase();
  const email = String(form.get('email') || '').trim().toLowerCase();
  const password = String(form.get('password') || '');

  if (!subdomain || !email || !password) {
    return redirect('/auth/masuk?error=Lengkapi+semua+field', 303);
  }

  const res = await gql(
    `mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken refreshToken } }`,
    { a: { subdomain, email, password } },
  );

  const payload = res?.data?.authLogin;
  if (!payload?.accessToken) {
    const msg = res?.errors?.[0]?.extensions?.code ?? 'LOGIN_GAGAL';
    return redirect(`/auth/masuk?error=${encodeURIComponent(msg)}`, 303);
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
  return redirect('/profil', 303);
};
