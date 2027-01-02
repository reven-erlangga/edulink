import type { APIRoute } from 'astro';
import { revokeSession } from '@/lib/auth-service';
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

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const isJson = (request.headers.get('content-type') ?? '').includes('application/json');
  let sessionId = '';
  if (isJson) {
    const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    sessionId = String(body.sessionId ?? body.id ?? '').trim();
  } else {
    const form = await request.formData();
    sessionId = String(form.get('sessionId') || '').trim();
  }
  const token = bearerToken(request) || cookies.get(AT_COOKIE)?.value || '';
  if (!token) {
    if (isJson) return jsonResponse(request, { reason: 'UNAUTHORIZED' }, 401);
    return redirect('/auth/login', 303);
  }
  if (!sessionId) {
    if (isJson) return jsonResponse(request, { reason: 'VALIDATION_FAILED' }, 400);
    return redirect('/settings/profile/devices?error=VALIDATION_FAILED', 303);
  }
  const res = await revokeSession(token, sessionId);
  if (!res.ok) {
    const code = res.error?.reason ?? 'FAILED';
    if (isJson) return jsonResponse(request, { reason: code }, res.status);
    return redirect(`/settings/profile/devices?error=${encodeURIComponent(code)}`, 303);
  }
  if (isJson) return jsonResponse(request, { ok: true, id: sessionId });
  return redirect('/settings/profile/devices?ok=1', 303);
};
