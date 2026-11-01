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

/** Placeholder sampai API FastAPI siap (Fase 1). */
export async function resolveTenantFromHost(slug: string): Promise<TenantSummary | null> {
  if (slug === DEMO_TENANT_SLUG) {
    return {
      id: 'e4552b82-2f7c-4607-9a67-58c813ff0390',
      slug,
      name: 'Yayasan Demo EduLink',
      status: 'active',
      branding: {},
    };
  }

  // TODO(Fase 1): query API / database, validasi status tenant
  return null;
}
