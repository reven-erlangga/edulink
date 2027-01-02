import type { APIRoute } from 'astro';
import { exchangeHandoff } from '@/lib/handoff';
import type { Surface } from '@/lib/hydra';
import { applyNoStore } from '@/lib/session-cookies';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

/**
 * Penukaran code handoff sekali pakai (lihat docs/auth-bff-spa-unification.md).
 * Code itu kredensialnya — guard Origin tetap berlaku, CSRF tidak diperlukan.
 * Respons hanya berisi access token berumur pendek untuk memori SPA;
 * refresh/ID token tidak pernah meninggalkan BFF.
 */
export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const POST: APIRoute = async ({ request }) => {
  const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
  const code = String(body.code ?? '');
  const rawSurface = String(body.surface ?? '');
  const surface: Surface =
    rawSurface === 'teacher' || rawSurface === 'education' || rawSurface === 'client' ? rawSurface : 'client';
  const exchanged = exchangeHandoff(code, surface);
  if (!exchanged) {
    return applyNoStore(jsonResponse(request, { reason: 'HANDOFF_INVALID' }, 401));
  }
  return applyNoStore(
    jsonResponse(request, {
      access_token: exchanged.accessToken,
      expires_in: exchanged.expiresIn,
      token_type: 'bearer',
    }),
  );
};
