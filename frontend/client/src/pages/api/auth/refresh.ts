import type { APIRoute } from 'astro';
import { refreshAccessToken } from '@/lib/auth-service';
import { hydraEnabled, refreshViaHydra, type Surface } from '@/lib/hydra';
import {
  AT_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  IDT_COOKIE,
  REFRESH_MAX_AGE,
  RT_COOKIE,
  applyNoStore,
  clearSessionCookies,
  sessionCookieOptions,
} from '@/lib/session-cookies';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

/**
 * Refresh sesi terpadu semua surface (lihat docs/auth-bff-spa-unification.md).
 * Refresh token hanya ada di cookie httpOnly; endpoint ini menukarnya di
 * Hydra server-side, merotasi cookie, dan mengembalikan hanya access token
 * baru untuk memori SPA. Dipanggil dengan credentials + CSRF (guard).
 */
export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

function surfaceFromCookie(value: string | undefined): Surface {
  return value === 'teacher' || value === 'education' || value === 'client' ? value : 'client';
}

export const POST: APIRoute = async ({ request, cookies }) => {
  const refreshToken = cookies.get(RT_COOKIE)?.value;
  if (!refreshToken) {
    return applyNoStore(jsonResponse(request, { reason: 'TOKEN_INVALID' }, 401));
  }
  const surface = surfaceFromCookie(cookies.get(AUTH_SURFACE_COOKIE)?.value);
  // Cabang sama dengan middleware: token dari alur Hydra BFF di-refresh
  // langsung ke Hydra dengan client surface penerbitnya; token dari login
  // credentials diterbitkan apps/auth (client edulink-auth) sehingga wajib
  // lewat POST /api/v1/auth/refresh miliknya.
  const viaAuthService = hydraEnabled ? null : await refreshAccessToken(refreshToken);
  const refreshed = hydraEnabled
    ? await refreshViaHydra(refreshToken, surface)
    : viaAuthService?.ok && viaAuthService.data?.access_token
      ? {
          at: viaAuthService.data.access_token,
          rt: viaAuthService.data.refresh_token ?? refreshToken,
          expiresIn: viaAuthService.data.expires_in ?? 900,
          idToken: viaAuthService.data.id_token,
        }
      : null;
  if (!refreshed) {
    clearSessionCookies(cookies);
    return applyNoStore(jsonResponse(request, { reason: 'TOKEN_INVALID' }, 401));
  }
  const maxAge = Math.max(60, refreshed.expiresIn - 30);
  cookies.set(AT_COOKIE, refreshed.at, sessionCookieOptions(maxAge));
  cookies.set(RT_COOKIE, refreshed.rt, sessionCookieOptions(REFRESH_MAX_AGE));
  if (refreshed.idToken) {
    cookies.set(IDT_COOKIE, refreshed.idToken, sessionCookieOptions(REFRESH_MAX_AGE));
  }
  cookies.set(
    HYDRA_EXP_COOKIE,
    String(Math.floor(Date.now() / 1000) + refreshed.expiresIn),
    sessionCookieOptions(REFRESH_MAX_AGE),
  );
  return applyNoStore(
    jsonResponse(request, {
      access_token: refreshed.at,
      expires_in: refreshed.expiresIn,
      token_type: 'bearer',
    }),
  );
};
