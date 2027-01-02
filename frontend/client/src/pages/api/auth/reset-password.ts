import type { APIRoute } from 'astro';
import { resetPassword } from '@/lib/auth-service';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const POST: APIRoute = async ({ request, redirect }) => {
  const isJson = (request.headers.get('content-type') ?? '').includes('application/json');
  let token = '';
  let password = '';
  let confirm = '';
  // Reset berbasis token: tenant tidak dipakai untuk otorisasi. Bila halaman
  // login bersama meneruskan login_challenge, challenge itu diteruskan ke
  // redirect error agar konteks tenant halaman tetap terverifikasi server.
  let loginChallenge = '';
  if (isJson) {
    const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    token = String(body.token ?? '').trim();
    password = String(body.password ?? '');
    confirm = String(body.confirmPassword ?? body.confirm ?? '');
    loginChallenge = String(body.login_challenge ?? '').trim();
  } else {
    const form = await request.formData();
    token = String(form.get('token') || '').trim();
    password = String(form.get('password') || '');
    confirm = String(form.get('confirmPassword') || form.get('confirm') || '');
    loginChallenge = String(form.get('login_challenge') || '').trim();
  }
  const challengeQuery = loginChallenge ? `&login_challenge=${encodeURIComponent(loginChallenge)}` : '';

  const fail = (status: number, reason: string): Response => {
    if (isJson) return jsonResponse(request, { ok: false, reason }, status);
    if (reason === 'RESET_TOKEN_INVALID') {
      return redirect(`/auth/forgot-password?error=${reason}${challengeQuery}`, 303);
    }
    return redirect(
      `/auth/forgot-password?token=${encodeURIComponent(token)}&error=${encodeURIComponent(reason)}${challengeQuery}`,
      303,
    );
  };

  if (!token || !password) return fail(400, 'EMPTY_FIELDS');
  if (password !== confirm) return fail(400, 'PASSWORD_MISMATCH');

  const res = await resetPassword(token, password);
  if (!res.ok) {
    const code = res.error?.reason ?? 'FAILED';
    if (code === 'RESET_TOKEN_INVALID') return fail(400, 'RESET_TOKEN_INVALID');
    if (code === 'VALIDATION_FAILED') return fail(400, 'VALIDATION_FAILED');
    return fail(503, 'SERVICE_UNAVAILABLE');
  }
  if (isJson) return jsonResponse(request, { ok: true });
  return redirect('/auth/forgot-password?ok=1', 303);
};
