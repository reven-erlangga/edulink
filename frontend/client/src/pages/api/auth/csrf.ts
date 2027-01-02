import type { APIRoute } from 'astro';
import { applyNoStore, ensureCsrfToken } from '@/lib/session-cookies';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

/**
 * Penerbit token CSRF untuk SPA (double-submit): cookie-nya httpOnly,
 * nilainya di-echo di body agar SPA dapat mengirimkannya sebagai header
 * `x-csrf-token` pada POST credentialed (refresh/logout/sesi).
 */
export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const GET: APIRoute = async ({ request, cookies }) => {
  const csrfToken = ensureCsrfToken(cookies);
  return applyNoStore(jsonResponse(request, { csrfToken }));
};
