/** Resolusi tenant/surface dari hostname (cerminan client/src/lib/tenant.ts). */

export type HostSurface = 'teacher' | 'education';

export function surfaceFromHost(hostname: string): HostSurface | null {
  const first = hostname.split(':')[0]?.split('.')[0] ?? '';
  if (first === 'guru') return 'teacher';
  if (first === 'belajar') return 'education';
  return null;
}

/**
 * Tenant slug dari host: guru./belajar. → label berikutnya;
 * <slug>.localhost → slug; bare localhost/127 → fallback (dev bypass).
 */
export function tenantSlugFromHost(hostname: string, fallback: string): string {
  const host = hostname.split(':')[0] ?? '';
  if (host === 'localhost' || host === '127.0.0.1') return fallback;
  const parts = host.split('.');
  // Surface host butuh label tenant: guru.<tenant>.localhost (3) atau
  // guru.<tenant>.<domain> (4+). guru.<domain> tanpa tenant → fallback dev.
  if (surfaceFromHost(host)) {
    const hasTenantLabel = parts.length >= 4 || (parts.length === 3 && host.endsWith('.localhost'));
    return hasTenantLabel ? (parts[1] ?? fallback).toLowerCase() : fallback;
  }
  if (host.endsWith('.localhost')) return host.slice(0, -'.localhost'.length).toLowerCase() || fallback;
  if (parts.length >= 3) return (parts[0] ?? fallback).toLowerCase();
  return fallback;
}
