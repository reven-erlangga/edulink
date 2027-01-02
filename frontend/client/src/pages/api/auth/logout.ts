import type { APIRoute } from 'astro';
import { logoutTokens } from '@/lib/auth-service';
import {
  AT_COOKIE,
  RT_COOKIE,
  IDT_COOKIE,
  clearSessionCookies,
  applyNoStore,
} from '@/lib/session-cookies';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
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
  return applyNoStore(redirect(target, 303));
};
