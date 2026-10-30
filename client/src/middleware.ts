/**
 * Astro middleware · tenancy resolution (plans/03 §3.6).
 *
 * ATURAN KEAMANAN:
 * - `tenant_id` SELALU berasal dari subdomain yang sudah divalidasi server-side.
 * - JANGAN pernah mempercayai header dari browser (X-Tenant) untuk otorisasi.
 * - Context ini hanya untuk rendering; otorisasi tetap di API (RLS + permission).
 */
import type { MiddlewareHandler } from 'astro';
import { resolveTenantFromHost, DEMO_TENANT_SLUG } from '@/lib/tenant';

export const onRequest: MiddlewareHandler = async (context, next) => {
  const { pathname } = context.url;

  // Route publik (login, aktivasi, health) tidak butuh tenant context
  const isPublicRoute =
    pathname.startsWith('/auth') ||
    pathname.startsWith('/aktivasi') ||
    pathname.startsWith('/ppdb') ||
    pathname === '/healthz';

  if (isPublicRoute) {
    return next();
  }

  // Bypass lokal: perlu tenant demo supaya `localhost` bisa dipakai tanpa setup DNS.
  //
  // Tanpa prefix PUBLIC_ → `import.meta.env` ini TIDAK pernah sampai ke browser,
  // dan nilainya dibake dari `.env` saat build (plans/03 §3.6).
  // Double guard: wajib flag aktif DAN hostname lokal.
  const localDevBypass =
    import.meta.env.TENANT_DEV_BYPASS === 'true' &&
    import.meta.env.PROD === false &&
    ['localhost', '127.0.0.1'].includes(context.url.hostname.split(':')[0] ?? '');

  const slug = localDevBypass ? DEMO_TENANT_SLUG : extractSlug(context.url.hostname);

  if (!slug) {
    return new Response('Tenant tidak ditemukan', { status: 404 });
  }

  // TODO(Fase 1): resolve ke DB + validasi status tenant (active/suspended)
  const tenant = await resolveTenantFromHost(slug);

  if (!tenant) {
    return new Response('Tenant tidak ditemukan atau tidak aktif', { status: 404 });
  }

  // Taruh di locals, bukan di client: token tidak boleh turun ke browser
  context.locals.tenant = tenant;

  const response = await next();
  response.headers.set('X-Frame-Options', 'DENY');
  response.headers.set('Referrer-Policy', 'strict-origin-when-cross-origin');
  return response;
};

/** subdomain → slug tenant. Root domain & localhost mengembalikan null. */
function extractSlug(hostname: string): string | null {
  const host = hostname.split(':')[0] ?? '';

  if (host === 'localhost' || host === '127.0.0.1') return null;

  const parts = host.split('.');
  if (parts.length < 3) return null; // mis. edulink.id (bukan tenant)

  const slug = parts[0];
  return slug && slug !== 'www' && slug !== 'admin' ? slug : null;
}
