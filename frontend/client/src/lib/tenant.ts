/**
 * Tenant resolution (server-only).
 *
 * PERINGATAN: file ini hanya boleh di-import dari Astro middleware/server code.
 * Jangan pernah di-import dari komponen Svelte yang di-hydrate ke client.
 */

export interface TenantSummary {
  id: string;
  slug: string;
  name: string;
  status: 'pending' | 'onboarding' | 'active' | 'past_due' | 'suspended' | 'terminated';
  branding: {
    logoUrl?: string;
    primaryColor?: string;
  };
}

/** Slug tenant yang dipakai untuk development lokal. Sesuai catalog backend. */
export const DEMO_TENANT_SLUG = 'demo';

const LOCAL_HOSTS = ['localhost', '127.0.0.1'];

export type HostSurface = 'teacher' | 'education';

/**
 * Surface dari label pertama host: guru.* → teacher, belajar.* → education.
 * Host tenant biasa (demo.localhost, yadika.edulink.com) → null (admin).
 */
export function surfaceFromHost(hostname: string): HostSurface | null {
  const host = hostname.split(':')[0] ?? '';
  const first = host.split('.')[0] ?? '';
  if (first === 'guru') return 'teacher';
  if (first === 'belajar') return 'education';
  return null;
}

/** Label host yang bukan tenant (infrastruktur/shared). */
const RESERVED_HOST_LABELS = new Set(['www', 'admin', 'login', 'auth']);

/** subdomain → tenant slug. Root domain & bare localhost return null. */
export function extractTenantSlug(hostname: string): string | null {
  const host = hostname.split(':')[0] ?? '';

  if (LOCAL_HOSTS.includes(host)) return null;

  const parts = host.split('.');

  // Surface host (guru./belajar.): tenant adalah label berikutnya
  // (guru.demo.localhost → demo, guru.yadika.edulink.com → yadika).
  // guru.<domain> tanpa label tenant (guru.edulink.id) → null.
  if (surfaceFromHost(host)) {
    const hasTenantLabel = parts.length >= 4 || (parts.length === 3 && host.endsWith('.localhost'));
    if (!hasTenantLabel) return null;
    const slug = parts[1] ?? '';
    return slug && !RESERVED_HOST_LABELS.has(slug) ? slug : null;
  }

  // dev multi-tenant: <slug>.localhost
  if (host.endsWith('.localhost')) {
    const slug = host.slice(0, -'.localhost'.length);
    return slug && !RESERVED_HOST_LABELS.has(slug) ? slug : null;
  }

  if (parts.length < 3) return null; // e.g. edulink.id (not a tenant)

  const slug = parts[0];
  return slug && !RESERVED_HOST_LABELS.has(slug) ? slug : null;
}

/**
 * Resolve tenant slug dari Host header request — server-validated.
 * Bare localhost memakai dev bypass (double-guard flag + non-prod build).
 */
export function tenantSlugForHost(hostname: string): string | null {
  const host = hostname.split(':')[0] ?? '';

  if (LOCAL_HOSTS.includes(host)) {
    const metaEnv = (import.meta as { env?: Record<string, unknown> }).env;
    const localDevBypass = metaEnv?.TENANT_DEV_BYPASS === 'true' && metaEnv?.PROD === false;
    return localDevBypass ? DEMO_TENANT_SLUG : null;
  }

  return extractTenantSlug(host);
}

const resolveCache = new Map<string, { at: number; value: TenantSummary | null }>();
const RESOLVE_CACHE_TTL_MS = 60_000;

const DEMO_FALLBACK: TenantSummary = {
  id: 'e4552b82-2f7c-4607-9a67-58c813ff0390',
  slug: DEMO_TENANT_SLUG,
  name: 'Yayasan Demo EduLink',
  status: 'active',
  branding: {},
};

/**
 * Resolusi slug → ringkasan tenant dari backend (query publik
 * `tenantBySubdomain`, plans/30 §5.7) dengan cache proses 60 detik.
 * Hanya tenant berstatus `active` yang ter-resolve; backend tidak
 * terjangkau → fallback khusus demo agar dev lokal tetap bisa dibuka.
 */
export async function resolveTenantFromHost(slug: string): Promise<TenantSummary | null> {
  const hit = resolveCache.get(slug);
  if (hit && Date.now() - hit.at < RESOLVE_CACHE_TTL_MS) return hit.value;

  let result: TenantSummary | null = null;
  try {
    const { gql } = await import('./gql/server');
    const res = await gql<{
      tenantBySubdomain: { id: string; slug: string; name: string; status: string; logoUrl?: string | null } | null;
    }>(`query($s: String!) { tenantBySubdomain(subdomain: $s) { id slug name status logoUrl } }`, { s: slug });
    const t = res.data?.tenantBySubdomain;
    if (t && t.status === 'active') {
      result = {
        id: t.id, slug: t.slug, name: t.name, status: 'active',
        branding: t.logoUrl ? { logoUrl: t.logoUrl } : {},
      };
    }
  } catch {
    /* backend tidak terjangkau — fallback khusus demo di bawah */
  }
  // Dev/demo fallback juga berlaku saat backend GraphQL sudah tidak tersedia
  // (gateway GraphQL belum di-rewire ke microservices).
  if (!result && slug === DEMO_TENANT_SLUG) result = DEMO_FALLBACK;

  resolveCache.set(slug, { at: Date.now(), value: result });
  return result;
}
