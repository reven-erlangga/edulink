import type { APIRoute } from 'astro';
import { tenantSlugForHost } from '@/lib/tenant';
import { requestPasswordReset } from '@/lib/auth-service';
import { jsonResponse, publicAuthCors } from '@/lib/cors';
import { tenantSlugFromLoginChallenge } from '@/lib/hydra';

const NON_TENANT_SLUGS = new Set(['login', 'www', 'admin', 'auth']);
const GENERIC_MESSAGE = 'Jika email terdaftar, tautan reset password telah dikirim';

/**
 * Public mutation (BFF): request a reset link by identifier.
 *
 * Tenant authority here is ALWAYS server-side: (1) the server-validated Host
 * of this request, or (2) on the shared Hydra login host (`login.*`) the
 * tenant verified from the login challenge (request_url behind the
 * challenge). A `tenant`/`subdomain` value in the form or JSON body is
 * never trusted — it is ignored entirely.
 * Form submissions redirect to generic `?sent=1`; JSON callers (teacher /
 * education SPAs) receive a JSON response with CORS headers.
 */
async function tenantForRequest(request: Request, loginChallenge: string): Promise<string> {
  const host = request.headers.get('host') ?? new URL(request.url).host;
  const hostSlug = tenantSlugForHost(host);
  if (hostSlug && !NON_TENANT_SLUGS.has(hostSlug)) return hostSlug;
  if (loginChallenge) {
    return (await tenantSlugFromLoginChallenge(loginChallenge)) ?? '';
  }
  return '';
}

export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const POST: APIRoute = async ({ request, redirect }) => {
  const isJson = (request.headers.get('content-type') ?? '').includes('application/json');
  let identifier = '';
  let loginChallenge = '';
  if (isJson) {
    const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    identifier = String(body.identifier ?? body.email ?? '').trim();
    loginChallenge = String(body.login_challenge ?? '').trim();
  } else {
    const form = await request.formData();
    identifier = String(form.get('identifier') || form.get('email') || '').trim();
    loginChallenge = String(form.get('login_challenge') || '').trim();
  }
  const host = request.headers.get('host') ?? new URL(request.url).host;
  const tenant = await tenantForRequest(request, loginChallenge);
  // Redirects carry only server-derived values: login_challenge passthrough
  // (tenant host case derives from Host) — never a body-supplied tenant.
  const tenantQs = tenant
    ? `&tenant=${encodeURIComponent(tenant)}`
    : loginChallenge
      ? `&login_challenge=${encodeURIComponent(loginChallenge)}`
      : '';

  const finish = (status: number, body: { ok: boolean; reason?: string; message?: string }): Response => {
    if (isJson) return jsonResponse(request, body, status);
    if (!body.ok) {
      const code = body.reason ?? 'FAILED';
      return redirect(`/auth/forgot-password?error=${encodeURIComponent(code)}${tenantQs}`, 303);
    }
    return redirect(`/auth/forgot-password?sent=1${tenantQs}`, 303);
  };

  if (!tenant) return finish(400, { ok: false, reason: 'TENANT_NOT_FOUND' });
  if (!identifier) return finish(400, { ok: false, reason: 'EMPTY_IDENTIFIER' });

  const res = await requestPasswordReset({ tenant, identifier, host });
  if (!res.ok) {
    const code = res.error?.reason ?? 'FAILED';
    if (code === 'RATE_LIMITED') return finish(429, { ok: false, reason: 'RATE_LIMITED' });
    if (code === 'VALIDATION_FAILED') return finish(400, { ok: false, reason: 'VALIDATION_FAILED' });
    if (code === 'AUTH_UNAVAILABLE' || res.status >= 500) {
      return finish(503, { ok: false, reason: 'SERVICE_UNAVAILABLE' });
    }
  }
  // Generic response for existing/unknown/inactive accounts alike.
  return finish(200, { ok: true, message: GENERIC_MESSAGE });
};
