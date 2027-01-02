import type { APIRoute } from 'astro';
import { refreshHydraSession, type Surface } from '@/lib/hydra';
import { sharedRefreshFlight } from '@/lib/refresh-flight';
import {
  AT_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  REFRESH_MAX_AGE,
  RT_COOKIE,
  applyNoStore,
  clearSessionCookies,
  sessionCookieOptions,
} from '@/lib/session-cookies';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

/**
 * Refresh sesi terpadu semua surface (lihat docs/auth-bff-spa-unification.md).
 * Refresh token hanya ada di cookie httpOnly; endpoint ini menukarnya
 * server-side lewat jalur yang sama dengan middleware
 * (sharedRefreshFlight + refreshHydraSession: client surface penerbit,
 * lalu apps/auth), merotasi cookie, dan mengembalikan hanya access token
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
  const refreshed = await sharedRefreshFlight.run('hydra', refreshToken, () =>
    refreshHydraSession(refreshToken, surface),
  );
  if (!refreshed) {
    clearSessionCookies(cookies);
    return applyNoStore(jsonResponse(request, { reason: 'TOKEN_INVALID' }, 401));
  }
  const expiresIn = refreshed.expiresIn ?? 900;
  const maxAge = Math.max(60, expiresIn - 30);
  cookies.set(AT_COOKIE, refreshed.at, sessionCookieOptions(maxAge));
  cookies.set(RT_COOKIE, refreshed.rt, sessionCookieOptions(REFRESH_MAX_AGE));
  cookies.set(
    HYDRA_EXP_COOKIE,
    String(Math.floor(Date.now() / 1000) + expiresIn),
    sessionCookieOptions(REFRESH_MAX_AGE),
  );
  return applyNoStore(
    jsonResponse(request, {
      access_token: refreshed.at,
      expires_in: expiresIn,
      token_type: 'bearer',
    }),
  );
};
