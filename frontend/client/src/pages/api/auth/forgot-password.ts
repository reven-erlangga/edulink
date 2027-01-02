import type { APIRoute } from 'astro';
import { tenantSlugForHost } from '@/lib/tenant';
import { requestPasswordReset } from '@/lib/auth-service';
import { jsonResponse, publicAuthCors } from '@/lib/cors';

const NON_TENANT_SLUGS = new Set(['login', 'www', 'admin', 'auth']);
const SLUG_RE = /^[a-z0-9][a-z0-9-]{0,62}$/;
const GENERIC_MESSAGE = 'Jika email terdaftar, tautan reset password telah dikirim';

/**
 * Public mutation (BFF): request a reset link by identifier.
 * Tenant comes from the server-validated Host. When the page is served from
 * the shared Hydra login host (`login.*`), the tenant is carried from the
 * server-derived login challenge via the hidden field and validated here.
 * Form submissions redirect to generic `?sent=1`; JSON callers (teacher /
 * education SPAs) receive a JSON response with CORS headers.
 */
function tenantForRequest(request: Request, formTenant: string): string {
  const host = request.headers.get('host') ?? new URL(request.url).host;
  const hostSlug = tenantSlugForHost(host);
  if (hostSlug && !NON_TENANT_SLUGS.has(hostSlug)) return hostSlug;
  const explicit = formTenant.trim().toLowerCase();
  return SLUG_RE.test(explicit) ? explicit : '';
}

export const OPTIONS: APIRoute = async ({ request }) => {
  return new Response(null, { status: 204, headers: publicAuthCors(request) });
};

export const POST: APIRoute = async ({ request, redirect }) => {
  const isJson = (request.headers.get('content-type') ?? '').includes('application/json');
  let identifier = '';
  let formTenant = '';
  if (isJson) {
    const body = (await request.json().catch(() => ({}))) as Record<string, unknown>;
    identifier = String(body.identifier ?? body.email ?? '').trim();
    formTenant = String(body.tenant ?? body.subdomain ?? '');
  } else {
    const form = await request.formData();
    identifier = String(form.get('identifier') || form.get('email') || '').trim();
    formTenant = String(form.get('tenant') || form.get('subdomain') || '');
  }
  const tenant = tenantForRequest(request, formTenant);

  const finish = (status: number, body: { ok: boolean; reason?: string; message?: string }): Response => {
    if (isJson) return jsonResponse(request, body, status);
    if (!body.ok) {
      const code = body.reason ?? 'FAILED';
      return redirect(`/auth/forgot-password?error=${encodeURIComponent(code)}&tenant=${encodeURIComponent(tenant)}`, 303);
    }
    return redirect(`/auth/forgot-password?sent=1&tenant=${encodeURIComponent(tenant)}`, 303);
  };

  if (!tenant) return finish(400, { ok: false, reason: 'TENANT_NOT_FOUND' });
  if (!identifier) return finish(400, { ok: false, reason: 'EMPTY_IDENTIFIER' });

  const res = await requestPasswordReset({ tenant, identifier });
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
