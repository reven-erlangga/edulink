import type { APIRoute } from 'astro';
import { logoutTokens } from '@/lib/auth-service';
import {
  AT_COOKIE,
  RT_COOKIE,
  IDT_COOKIE,
  clearSessionCookies,
  applyNoStore,
} from '@/lib/session-cookies';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  // Mode JSON untuk SPA (credentialed): respons { logout_url } alih-alih
  // redirect, agar pemanggil yang mengontrol navigasi akhir. Form biasa
  // dari halaman client tetap memakai redirect 303 seperti sebelumnya.
  const isJson = (request.headers.get('content-type') ?? '').includes('application/json');

  const accessToken = cookies.get(AT_COOKIE)?.value;
  const refreshToken = cookies.get(RT_COOKIE)?.value;
  const idToken = cookies.get(IDT_COOKIE)?.value;
  const postLogoutRedirectUri = new URL('/auth/login', request.url).toString();

  let logoutUrl = '';
  if (accessToken || refreshToken || idToken) {
    const res = await logoutTokens({
      accessToken,
      refreshToken,
      idTokenHint: idToken,
      postLogoutRedirectUri,
    });
    if (res.ok && res.data?.logout_url) {
      logoutUrl = res.data.logout_url;
    }
  }

  // Hapus SEMUA cookie sesi (legacy + Hydra + ID token + PKCE per surface).
  clearSessionCookies(cookies);
  const target = logoutUrl && /^https?:\/\//.test(logoutUrl) ? logoutUrl : '/auth/login';
  if (isJson) {
    const absolute = /^https?:\/\//.test(target) ? target : new URL(target, request.url).toString();
    return applyNoStore(jsonResponse(request, { logout_url: absolute }));
  }
  return applyNoStore(redirect(target, 303));
};
