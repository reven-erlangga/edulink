import type { APIRoute } from 'astro';
import { listSessions } from '@/lib/auth-service';
import { AT_COOKIE } from '@/lib/session-cookies';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

function bearerToken(request: Request): string {
  const raw = request.headers.get('authorization') ?? '';
  const m = raw.match(/^Bearer\s+(.+)$/i);
  return m?.[1]?.trim() ?? '';
}

export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const GET: APIRoute = async ({ request, cookies }) => {
  const token = bearerToken(request) || cookies.get(AT_COOKIE)?.value || '';
  if (!token) return jsonResponse(request, { reason: 'TOKEN_INVALID' }, 401);
  const res = await listSessions(token);
  if (!res.ok) {
    return jsonResponse(
      request,
      { reason: res.error?.reason ?? 'FAILED', message: res.error?.message },
      res.status,
    );
  }
  return jsonResponse(request, { sessions: res.data ?? [] });
};
