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

/** Slug tenant yang dipakai untuk development lokal. */
export const DEMO_TENANT_SLUG = 'smpn1';

/** Placeholder sampai API FastAPI siap (Fase 1). */
export async function resolveTenantFromHost(slug: string): Promise<TenantSummary | null> {
  if (slug === DEMO_TENANT_SLUG) {
    return {
      id: '00000000-0000-0000-0000-000000000001',
      slug,
      name: 'SMP Negeri 1 Bandung',
      status: 'active',
      branding: {},
    };
  }

  // TODO(Fase 1): query API / database, validasi status tenant
  return null;
}
