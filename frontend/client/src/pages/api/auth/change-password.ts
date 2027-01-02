import type { APIRoute } from 'astro';
import { changePassword } from '@/lib/auth-service';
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
  let oldPassword = '';
  let newPassword = '';
  if (isJson) {
    const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    oldPassword = String(body.oldPassword ?? body.old_password ?? '');
    newPassword = String(body.newPassword ?? body.new_password ?? '');
  } else {
    const form = await request.formData();
    oldPassword = String(form.get('oldPassword') || '');
    newPassword = String(form.get('newPassword') || '');
  }
  const token = bearerToken(request) || cookies.get(AT_COOKIE)?.value || '';
  if (!token) {
    if (isJson) return jsonResponse(request, { reason: 'UNAUTHORIZED' }, 401);
    return redirect('/auth/login', 303);
  }
  if (!oldPassword || !newPassword) {
    if (isJson) return jsonResponse(request, { reason: 'VALIDATION_FAILED' }, 400);
    return redirect('/settings/profile/change-password?error=VALIDATION_FAILED', 303);
  }
  const res = await changePassword(token, oldPassword, newPassword);
  if (!res.ok) {
    const code = res.error?.reason ?? 'FAILED';
    if (isJson) return jsonResponse(request, { reason: code }, res.status);
    return redirect(`/settings/profile/change-password?error=${encodeURIComponent(code)}`, 303);
  }
  if (isJson) return jsonResponse(request, { ok: true });
  return redirect('/settings/profile/change-password?ok=1', 303);
};
