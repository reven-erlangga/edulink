import type { APIRoute } from 'astro';
import { revokeAllSessions } from '@/lib/auth-service';
import { AT_COOKIE, clearSessionCookies } from '@/lib/session-cookies';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

function bearerToken(request: Request): string {
  const raw = request.headers.get('authorization') ?? '';
  const m = raw.match(/^Bearer\s+(.+)$/i);
  return m?.[1]?.trim() ?? '';
}

export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const isJson = (request.headers.get('content-type') ?? '').includes('application/json');
  let keepCurrent = false;
  if (isJson) {
    const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    keepCurrent = Boolean(body.keepCurrent ?? body.keep_current ?? false);
  } else {
    const form = await request.formData().catch(() => null);
    keepCurrent = String(form?.get('keepCurrent') ?? '') === 'true';
  }
  const token = bearerToken(request) || cookies.get(AT_COOKIE)?.value || '';
  if (!token) {
    if (isJson) return jsonResponse(request, { reason: 'UNAUTHORIZED' }, 401);
    return redirect('/auth/login', 303);
  }
  const res = await revokeAllSessions(token, keepCurrent);
  if (!res.ok) {
    const code = res.error?.reason ?? 'FAILED';
    if (isJson) return jsonResponse(request, { reason: code }, res.status);
    return redirect(`/settings/profile/devices?error=${encodeURIComponent(code)}`, 303);
  }
  if (!keepCurrent && !isJson) clearSessionCookies(cookies);
  if (isJson) return jsonResponse(request, { ok: true, revoked: res.data?.revoked ?? 0 });
  return redirect('/settings/profile/devices?ok=1', 303);
};
